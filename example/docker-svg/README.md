# docker.svg rendering repro (go-gui)

Minimal standalone module that shows the [Simple Icons](https://simpleicons.org/) Docker logo via `gui.Svg`. In a browser the SVG is the normal whale + containers mark; in go-gui it often becomes a solid / jagged blob (especially at icon sizes with `SvgCfg.Color`).

## Dependency

Pinned to tip of `github.com/go-gui-org/go-gui` main as of this module
(`v0.101.1-0.20261210012436-79850c05ab21`). Retarget with:

```bash
go get github.com/go-gui-org/go-gui@main
# or a release tag:
go get github.com/go-gui-org/go-gui@latest
```

## Run

```bash
cd example/docker-svg
go run .                 # interactive window
go test -run TestDockerSVGShot -v   # soft-render → docker-svg-shot.png
```

Open `docker.svg` in a browser / image viewer for the expected shape, and compare to the window or `docker-svg-shot.png`.

## Expected for a bug report

- **Expected:** recognizable Docker whale with stacked containers.
- **Actual:** filled blob / broken silhouette (worse at ~24–48px and with `Color` override).
