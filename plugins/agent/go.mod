module github.com/dokix2/dk-plugins/plugins/agent

go 1.26.0

require (
	github.com/dokix2/dk-plugins/sdk v0.0.0
	github.com/pelletier/go-toml/v2 v2.4.3
	golang.org/x/mod v0.42.0
	golang.org/x/sys v0.49.0
)

replace github.com/dokix2/dk-plugins/sdk => ../../sdk
