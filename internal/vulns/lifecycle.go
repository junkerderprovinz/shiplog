package vulns

import (
	"context"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
)

// LifecycleAPI answers with the releases of a product and their end dates.
const LifecycleAPI = "https://endoflife.date/api/v1/products/"

// Lifecycle knows when a distribution release stopped getting security updates.
type Lifecycle struct{ *feed[map[string]string] }

// NewLifecycle reads the dates below base and keeps a copy under dir.
func NewLifecycle(base, dir string) *Lifecycle {
	return &Lifecycle{newFeed("the end dates of the distributions", filepath.Join(dir, "lifecycle.json"),
		func(ctx context.Context, client *http.Client) (map[string]string, error) {
			ends := map[string]string{}
			for distro, product := range map[string]string{"Debian": "debian", "Ubuntu": "ubuntu", "Alpine": "alpine-linux"} {
				var answer struct {
					Result struct {
						Releases []struct {
							Name string `json:"name"`
							End  string `json:"eolFrom"`
						} `json:"releases"`
					} `json:"result"`
				}
				if err := getJSON(ctx, client, base+product+"/", &answer); err != nil {
					return nil, err
				}
				if len(answer.Result.Releases) == 0 {
					return nil, fmt.Errorf("no releases of %s", distro)
				}
				for _, r := range answer.Result.Releases {
					ends[distro+" "+r.Name] = r.End
				}
			}
			return ends, nil
		})}
}

// Ended returns the day since which release, such as "Debian 11", gets no
// security updates, or "" while it still does or nobody knows.
func (l *Lifecycle) Ended(ctx context.Context, release string) string {
	end := l.get(ctx)[release]
	if end == "" || l.now().Format("2006-01-02") < end {
		return ""
	}
	return end
}

// baseSystem names the distribution release behind pkgs, or "" for packages
// of other kinds only.
func baseSystem(pkgs []Package) string {
	for _, p := range pkgs {
		distro, release, _ := strings.Cut(strings.TrimSuffix(p.Ecosystem, ":LTS"), ":")
		switch distro {
		case "Debian", "Ubuntu", "Alpine":
			return distro + " " + strings.TrimPrefix(release, "v")
		}
	}
	return ""
}
