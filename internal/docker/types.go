// Package docker builds and parses docker/podman CLI output for the
// session container panel. It does not dial SSH; callers supply Exec.
package docker

import "strings"

// Runtime is the detected container CLI on the remote host.
type Runtime string

const (
	RuntimeNone   Runtime = ""
	RuntimeDocker Runtime = "docker"
	RuntimePodman Runtime = "podman"
)

// DisplayName returns a short UI label for the runtime.
func (r Runtime) DisplayName() string {
	switch r {
	case RuntimeDocker:
		return "Docker"
	case RuntimePodman:
		return "Podman"
	default:
		return ""
	}
}

// ContainerFilter selects which containers the panel shows after a
// remote refresh (filtering is local).
type ContainerFilter string

const (
	FilterAll     ContainerFilter = "all"
	FilterRunning ContainerFilter = "running"
	FilterOther   ContainerFilter = "other"
)

// PanelSection is the containers / images segmented control.
type PanelSection string

const (
	SectionContainers PanelSection = "containers"
	SectionImages     PanelSection = "images"
)

// Container is one row from `ps -a` TSV output.
type Container struct {
	ID     string
	Name   string
	Image  string
	State  string // running, exited, …
	Status string // Up 2 hours, Exited (0) 3 days ago, …
	Ports  string
}

// Running reports whether the container looks active.
func (c Container) Running() bool {
	return strings.EqualFold(c.State, "running")
}

// Image is one row from `images` TSV output.
type Image struct {
	ID         string
	Repository string
	Tag        string
	Size       string
}

// Ref is the preferred delete/pull reference: repository:tag, or the
// image ID when the repository is dangling (<none>).
func (img Image) Ref() string {
	if img.Repository == "" || img.Repository == "<none>" {
		return img.ID
	}
	tag := img.Tag
	if tag == "" || tag == "<none>" {
		return img.Repository
	}
	return img.Repository + ":" + tag
}

// Dangling is true for untagged intermediate images.
func (img Image) Dangling() bool {
	return img.Repository == "<none>" || img.Tag == "<none>"
}

// Inspect is a trimmed docker/podman inspect payload for the expand pane.
type Inspect struct {
	ID            string
	Name          string
	Image         string
	Created       string
	Status        string
	RestartPolicy string
	Command       string
	Ports         []string
	Mounts        []string
	Networks      []string
}
