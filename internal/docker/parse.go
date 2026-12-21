package docker

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

// ParseContainers parses TSV lines from CmdListContainers.
// Bad rows are skipped; a truncated payload is rejected entirely.
func ParseContainers(out string) ([]Container, error) {
	if err := CheckTruncated(out); err != nil {
		return nil, err
	}
	var list []Container
	for _, line := range splitNonEmpty(out) {
		fields := strings.Split(line, "\t")
		if len(fields) < 6 {
			continue
		}
		c := Container{
			ID:     strings.TrimSpace(fields[0]),
			Name:   normalizeNames(fields[1]),
			Image:  strings.TrimSpace(fields[2]),
			State:  strings.TrimSpace(fields[3]),
			Status: strings.TrimSpace(fields[4]),
			Ports:  strings.TrimSpace(fields[5]),
		}
		if c.ID == "" {
			continue
		}
		list = append(list, c)
	}
	return list, nil
}

// ParseImages parses TSV lines from CmdListImages.
func ParseImages(out string) ([]Image, error) {
	if err := CheckTruncated(out); err != nil {
		return nil, err
	}
	var list []Image
	for _, line := range splitNonEmpty(out) {
		fields := strings.Split(line, "\t")
		if len(fields) < 4 {
			continue
		}
		img := Image{
			ID:         strings.TrimSpace(fields[0]),
			Repository: strings.TrimSpace(fields[1]),
			Tag:        strings.TrimSpace(fields[2]),
			Size:       strings.TrimSpace(fields[3]),
		}
		if img.ID == "" {
			continue
		}
		list = append(list, img)
	}
	return list, nil
}

// ParseInspect decodes docker/podman inspect JSON (array or single object).
// Environment variables are intentionally ignored.
func ParseInspect(out string) (Inspect, error) {
	if err := CheckTruncated(out); err != nil {
		return Inspect{}, err
	}
	raw := strings.TrimSpace(out)
	if raw == "" {
		return Inspect{}, fmt.Errorf("docker: empty inspect")
	}

	var objs []inspectObj
	if strings.HasPrefix(raw, "[") {
		if err := json.Unmarshal([]byte(raw), &objs); err != nil {
			return Inspect{}, fmt.Errorf("docker: inspect json: %w", err)
		}
	} else {
		var one inspectObj
		if err := json.Unmarshal([]byte(raw), &one); err != nil {
			return Inspect{}, fmt.Errorf("docker: inspect json: %w", err)
		}
		objs = []inspectObj{one}
	}
	if len(objs) == 0 {
		return Inspect{}, fmt.Errorf("docker: empty inspect")
	}
	return objs[0].toInspect(), nil
}

type inspectObj struct {
	ID      string      `json:"Id"`
	Name    string      `json:"Name"`
	Created string      `json:"Created"`
	Path    string      `json:"Path"`
	Args    flexStrings `json:"Args"`
	Config  *struct {
		Image      string      `json:"Image"`
		Cmd        flexStrings `json:"Cmd"`
		Entrypoint flexStrings `json:"Entrypoint"`
	} `json:"Config"`
	State *struct {
		Status string `json:"Status"`
	} `json:"State"`
	HostConfig *struct {
		RestartPolicy *struct {
			Name string `json:"Name"`
		} `json:"RestartPolicy"`
	} `json:"HostConfig"`
	NetworkSettings *struct {
		Ports    map[string][]inspectPortBinding `json:"Ports"`
		Networks map[string]json.RawMessage      `json:"Networks"`
	} `json:"NetworkSettings"`
	Mounts []struct {
		Type        string `json:"Type"`
		Source      string `json:"Source"`
		Destination string `json:"Destination"`
		RW          bool   `json:"RW"`
	} `json:"Mounts"`
}

type inspectPortBinding struct {
	HostIP   string `json:"HostIp"`
	HostPort string `json:"HostPort"`
}

// flexStrings accepts both a JSON string and an array of strings. Docker
// emits arrays, while Podman 4.x emits Config.Entrypoint as a string;
// rejecting it would break the whole inspect payload.
type flexStrings []string

func (f *flexStrings) UnmarshalJSON(data []byte) error {
	raw := bytes.TrimSpace(data)
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		*f = nil
		return nil
	}
	if raw[0] == '"' {
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return err
		}
		if s == "" {
			*f = nil
		} else {
			*f = []string{s}
		}
		return nil
	}
	var list []string
	if err := json.Unmarshal(raw, &list); err != nil {
		return err
	}
	*f = list
	return nil
}

func (o inspectObj) toInspect() Inspect {
	ins := Inspect{
		ID:      o.ID,
		Name:    strings.TrimPrefix(o.Name, "/"),
		Created: o.Created,
	}
	if o.Config != nil {
		ins.Image = o.Config.Image
		ins.Command = joinCmd([]string(o.Config.Entrypoint), []string(o.Config.Cmd))
	}
	if ins.Command == "" {
		ins.Command = joinCmd([]string{o.Path}, []string(o.Args))
	}
	if o.State != nil {
		ins.Status = o.State.Status
	}
	if o.HostConfig != nil && o.HostConfig.RestartPolicy != nil {
		ins.RestartPolicy = o.HostConfig.RestartPolicy.Name
	}
	if o.NetworkSettings != nil {
		for port, binds := range o.NetworkSettings.Ports {
			if len(binds) == 0 {
				ins.Ports = append(ins.Ports, port)
				continue
			}
			for _, b := range binds {
				host := b.HostIP
				if host == "" {
					host = "0.0.0.0"
				}
				ins.Ports = append(ins.Ports, fmt.Sprintf("%s:%s->%s", host, b.HostPort, port))
			}
		}
		for name := range o.NetworkSettings.Networks {
			ins.Networks = append(ins.Networks, name)
		}
	}
	for _, m := range o.Mounts {
		mode := "ro"
		if m.RW {
			mode = "rw"
		}
		src := m.Source
		if src == "" {
			src = m.Type
		}
		ins.Mounts = append(ins.Mounts, fmt.Sprintf("%s → %s (%s)", src, m.Destination, mode))
	}
	return ins
}

func joinCmd(parts ...[]string) string {
	var all []string
	for _, p := range parts {
		all = append(all, p...)
	}
	return strings.Join(all, " ")
}

func splitNonEmpty(out string) []string {
	var lines []string
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimRight(line, "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		lines = append(lines, line)
	}
	return lines
}

// normalizeNames takes the Names template field: docker prints a
// single name; podman may print [name] or comma-separated values.
func normalizeNames(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "[")
	s = strings.TrimSuffix(s, "]")
	if i := strings.IndexAny(s, ", "); i >= 0 {
		s = s[:i]
	}
	return strings.TrimPrefix(strings.TrimSpace(s), "/")
}

// MatchContainer applies local search + status filter.
func MatchContainer(c Container, q string, filter ContainerFilter) bool {
	switch filter {
	case FilterRunning:
		if !c.Running() {
			return false
		}
	case FilterOther:
		if c.Running() {
			return false
		}
	}
	q = strings.TrimSpace(strings.ToLower(q))
	if q == "" {
		return true
	}
	hay := strings.ToLower(c.ID + " " + c.Name + " " + c.Image + " " + c.Ports)
	return strings.Contains(hay, q)
}

// MatchImage applies local search against repository/tag/id.
func MatchImage(img Image, q string) bool {
	q = strings.TrimSpace(strings.ToLower(q))
	if q == "" {
		return true
	}
	hay := strings.ToLower(img.ID + " " + img.Repository + " " + img.Tag + " " + img.Ref())
	return strings.Contains(hay, q)
}
