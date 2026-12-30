package sshworkspace

import "testing"

func TestContainerProfileKeepsItsContext(t *testing.T) {
	for _, profile := range []Profile{
		ContainerProfile("docker", "web.1"),
		ContainerProfileAt("podman", "my.server+2", "web.1"),
	} {
		back, ok := ContainerProfileFromID(profile.ID)
		if !ok || back != profile || profile.Validate() != nil {
			t.Errorf("%q: %+v, %v, %v", profile.ID, back, ok, profile.Validate())
		}
	}
	for _, id := range []string{"containerat.docker.zz.web", "containerat.docker..web", "containerat.docker.2d78.web"} {
		if _, ok := ContainerProfileFromID(id); ok {
			t.Errorf("%q was read", id)
		}
	}
}
