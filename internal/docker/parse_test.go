package docker

import (
	"errors"
	"strings"
	"testing"
)

func TestParseContainersTSV(t *testing.T) {
	out := "" +
		"abc123\tweb\tnginx:latest\trunning\tUp 2 hours\t0.0.0.0:80->80/tcp\n" +
		"def456\t[db api]\tpostgres:15\texited\tExited (0) 1 day ago\t\n" +
		"bad-row-only-two\tfields\n"
	list, err := ParseContainers(out)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Fatalf("len=%d want 2", len(list))
	}
	if list[0].Name != "web" || list[0].Ports != "0.0.0.0:80->80/tcp" {
		t.Fatalf("row0=%+v", list[0])
	}
	if list[1].Name != "db" || !strings.EqualFold(list[1].State, "exited") {
		t.Fatalf("row1=%+v", list[1])
	}
}

func TestParseContainersTruncated(t *testing.T) {
	out := "abc123\tweb\tnginx\trunning\tUp\t80/tcp" + TruncatedSuffix
	if _, err := ParseContainers(out); !errors.Is(err, ErrTruncated) {
		t.Fatalf("err=%v want ErrTruncated", err)
	}
}

func TestParseImagesTSV(t *testing.T) {
	out := "" +
		"sha256:aaa\tnginx\tlatest\t187MB\n" +
		"sha256:bbb\t<none>\t<none>\t12MB\n"
	list, err := ParseImages(out)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Fatalf("len=%d", len(list))
	}
	if list[0].Ref() != "nginx:latest" {
		t.Fatalf("ref0=%q", list[0].Ref())
	}
	if !list[1].Dangling() || list[1].Ref() != "sha256:bbb" {
		t.Fatalf("row1=%+v ref=%q", list[1], list[1].Ref())
	}
}

func TestParseInspect(t *testing.T) {
	raw := `[{
		"Id": "abc",
		"Name": "/web",
		"Created": "2024-01-01T00:00:00Z",
		"Path": "nginx",
		"Args": ["-g","daemon off;"],
		"Config": {"Image":"nginx:latest","Cmd":["nginx","-g","daemon off;"],"Env":["SECRET=x"]},
		"State": {"Status":"running"},
		"HostConfig": {"RestartPolicy": {"Name":"unless-stopped"}},
		"NetworkSettings": {
			"Ports": {"80/tcp":[{"HostIp":"0.0.0.0","HostPort":"8080"}]},
			"Networks": {"bridge":{}}
		},
		"Mounts": [{"Type":"bind","Source":"/data","Destination":"/var/www","RW":true}]
	}]`
	ins, err := ParseInspect(raw)
	if err != nil {
		t.Fatal(err)
	}
	if ins.Name != "web" || ins.Image != "nginx:latest" {
		t.Fatalf("%+v", ins)
	}
	if ins.RestartPolicy != "unless-stopped" {
		t.Fatalf("policy=%q", ins.RestartPolicy)
	}
	if len(ins.Ports) != 1 || !strings.Contains(ins.Ports[0], "8080") {
		t.Fatalf("ports=%v", ins.Ports)
	}
	if len(ins.Mounts) != 1 || !strings.Contains(ins.Mounts[0], "/data") {
		t.Fatalf("mounts=%v", ins.Mounts)
	}
	if len(ins.Networks) != 1 || ins.Networks[0] != "bridge" {
		t.Fatalf("networks=%v", ins.Networks)
	}
	if strings.Contains(ins.Command, "SECRET") {
		t.Fatalf("command leaked env: %q", ins.Command)
	}
}

func TestParseInspectPodmanStringEntrypoint(t *testing.T) {
	raw := `[{
		"Id": "podman1",
		"Name": "/mariadb",
		"Path": "docker-entrypoint.sh",
		"Args": ["mariadbd"],
		"Config": {
			"Image": "docker.io/library/mariadb:latest",
			"Cmd": ["mariadbd"],
			"Entrypoint": "docker-entrypoint.sh"
		},
		"State": {"Status": "running"},
		"HostConfig": {"RestartPolicy": {"Name": "always"}},
		"NetworkSettings": {"Ports": {}, "Networks": {"podman": {}}}
	}]`
	ins, err := ParseInspect(raw)
	if err != nil {
		t.Fatal(err)
	}
	if ins.Command != "docker-entrypoint.sh mariadbd" {
		t.Fatalf("command=%q", ins.Command)
	}
	if ins.Image != "docker.io/library/mariadb:latest" || ins.RestartPolicy != "always" {
		t.Fatalf("inspect=%+v", ins)
	}
}

func TestParseInspectSingleObjectFlexibleFields(t *testing.T) {
	raw := `{
		"Id": "podman2",
		"Name": "/app",
		"Config": {
			"Image": "app:1",
			"Cmd": "run --port 8080",
			"Entrypoint": ["/bin/sh", "-c"]
		},
		"State": {"Status": "exited"}
	}`
	ins, err := ParseInspect(raw)
	if err != nil {
		t.Fatal(err)
	}
	if ins.Command != "/bin/sh -c run --port 8080" {
		t.Fatalf("command=%q", ins.Command)
	}
	if ins.Status != "exited" {
		t.Fatalf("status=%q", ins.Status)
	}
}

func TestParseInspectPodmanEmptyEntrypoint(t *testing.T) {
	raw := `[{
		"Id": "podman3",
		"Name": "/worker",
		"Config": {
			"Image": "worker:1",
			"Cmd": ["worker", "--serve"],
			"Entrypoint": ""
		}
	}]`
	ins, err := ParseInspect(raw)
	if err != nil {
		t.Fatal(err)
	}
	if ins.Command != "worker --serve" {
		t.Fatalf("command=%q", ins.Command)
	}
}

func TestValidateRejectsShellMeta(t *testing.T) {
	for _, id := range []string{"", "a b", "a;b", "a$(x)", "a`x`", `a'b`} {
		if err := ValidateContainerID(id); err == nil {
			t.Fatalf("expected reject for %q", id)
		}
	}
	if err := ValidateContainerID("web_1"); err != nil {
		t.Fatal(err)
	}
	if err := ValidateImageRef("ghcr.io/org/app:1.2"); err != nil {
		t.Fatal(err)
	}
	if err := ValidateImageRef("evil;rm"); err == nil {
		t.Fatal("expected reject")
	}
}

func TestCommandsQuoteID(t *testing.T) {
	cmd, err := CmdStart(RuntimeDocker, "web_1")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(cmd, "docker start") || !strings.Contains(cmd, "web_1") {
		t.Fatalf("cmd=%q", cmd)
	}
	if _, err := CmdStart(RuntimeDocker, "a;b"); err == nil {
		t.Fatal("expected reject")
	}
	if _, err := CmdListContainers(RuntimeNone); err == nil {
		t.Fatal("expected reject")
	}
}

func TestParseRuntimes(t *testing.T) {
	got := ParseRuntimes("docker podman\n")
	if len(got) != 2 || got[0] != RuntimeDocker || got[1] != RuntimePodman {
		t.Fatalf("both=%v", got)
	}
	got = ParseRuntimes("podman docker")
	if len(got) != 2 || got[0] != RuntimeDocker || got[1] != RuntimePodman {
		t.Fatalf("reordered=%v", got)
	}
	got = ParseRuntimes("podman")
	if len(got) != 1 || got[0] != RuntimePodman {
		t.Fatalf("podman-only=%v", got)
	}
	if ParseRuntimes("none") != nil || ParseRuntimes("") != nil {
		t.Fatal("none")
	}
	if PreferRuntime(got, RuntimeDocker) != RuntimePodman {
		t.Fatal("prefer falls back")
	}
	if PreferRuntime([]Runtime{RuntimeDocker, RuntimePodman}, RuntimePodman) != RuntimePodman {
		t.Fatal("prefer keeps current")
	}
}

func TestMatchContainer(t *testing.T) {
	c := Container{ID: "abc", Name: "web", Image: "nginx", State: "running", Ports: "80"}
	if !MatchContainer(c, "web", FilterAll) {
		t.Fatal("search")
	}
	if MatchContainer(c, "", FilterOther) {
		t.Fatal("filter other")
	}
	if !MatchContainer(c, "", FilterRunning) {
		t.Fatal("filter running")
	}
}
