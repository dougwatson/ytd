//go:build !js

package youtube

import "errors"

// evalJavascript would call a JavaScript function with arg. Only a browser can (eval_js.go):
// a JavaScript engine in Go is large, and YouTube's links have not needed it.
func evalJavascript(jsFunction, arg string) (string, error) {
	return "", errors.New("the link to this video is scrambled, and only a browser can unscramble it: use this program in GoCoder, https://gocoder.io/app/")
}
