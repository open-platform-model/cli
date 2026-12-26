module: "test.example/modules/initvalues@v0"
language: {
	version: "v0.17.0"
}
source: {
	kind: "self"
}
deps: {
	"opmodel.dev/catalogs/opm@v4": {
		v:       "v4.11.0"
		default: true
	}
	"opmodel.dev/core@v1": {
		v: "v1.2.0"
	}
}
