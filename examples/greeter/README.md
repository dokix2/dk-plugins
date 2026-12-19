# Greeter

[한국어](README.ko.md) · [Marketplace guide](../../README.md)

Start with a read-only command before adding an action that changes
files. With Go 1.26 installed, run both calls from this directory.
The second call shows how the plugin handles a missing name.

```sh
go run ./cmd/dk-greeter Ada
go run ./cmd/dk-greeter
```

The first call prints `Hello, Ada!`. Omit the name and you'll get
`Hello, world!`. The terminal and the read-only `greet` action call the
[same Go function](cmd/dk-greeter/main.go).

Greeter is a template. The verifier builds it locally. To try the JSON
action, [build a local catalog](../../sdk/README.md). You won't find
Greeter in the public catalog.
