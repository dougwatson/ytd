This is [github.com/kkdai/youtube](https://github.com/kkdai/youtube) v2.10.8 (MIT, see LICENSE), without its tests and commands. One thing is changed: `evalJavascript`, which unscrambles a link with YouTube's own JavaScript, does not use goja, a JavaScript engine in Go. In a browser it uses the browser's (`eval_js.go`). Elsewhere it gives an error (`eval_other.go`): YouTube's links were not scrambled when this was written (December 2026).

To move to a newer version, copy its files here and take `evalJavascript` and the import of goja out of `decipher.go` again.
