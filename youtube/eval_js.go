package youtube

import (
	"errors"
	"syscall/js"
	"time"
)

// evalFrame is a page that runs the JavaScript it is sent. Its policy lets it fetch nothing.
const evalFrame = `<meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src 'unsafe-inline' 'unsafe-eval'">
<script>
onmessage = function (event) {
  let result
  try {
    result = ['', String((0, eval)('(' + event.data[0] + ')')(event.data[1]))]
  } catch (err) {
    result = [String(err), '']
  }
  parent.postMessage(result, '*')
}
</script>`

// evalJavascript calls a JavaScript function with arg, and returns its result. The browser
// runs it, in a frame that cannot reach the page: it is YouTube's code.
func evalJavascript(jsFunction, arg string) (string, error) {
	window, document := js.Global(), js.Global().Get("document")
	frame := document.Call("createElement", "iframe")
	frame.Call("setAttribute", "sandbox", "allow-scripts")
	frame.Get("style").Set("display", "none")
	frame.Set("srcdoc", evalFrame)

	type answer struct{ err, result string }
	answers := make(chan answer, 1)
	onMessage := js.FuncOf(func(_ js.Value, args []js.Value) any {
		if args[0].Get("source").Equal(frame.Get("contentWindow")) {
			data := args[0].Get("data")
			select {
			case answers <- answer{data.Index(0).String(), data.Index(1).String()}:
			default: // it has answered before
			}
		}
		return nil
	})
	defer onMessage.Release()
	onLoad := js.FuncOf(func(js.Value, []js.Value) any {
		frame.Get("contentWindow").Call("postMessage", []any{jsFunction, arg}, "*")
		return nil
	})
	defer onLoad.Release()

	window.Call("addEventListener", "message", onMessage)
	defer window.Call("removeEventListener", "message", onMessage)
	frame.Set("onload", onLoad)
	document.Get("body").Call("appendChild", frame)
	defer frame.Call("remove")

	select {
	case a := <-answers:
		if a.err != "" {
			return "", errors.New(a.err)
		}
		return a.result, nil
	case <-time.After(10 * time.Second):
		return "", errors.New("YouTube's JavaScript gave no answer")
	}
}
