//go:build js && wasm

package main

import (
	"encoding/json"
	"syscall/js"

	ri "github.com/thegreatkashif/relayinvariant"
)

func invoke(_ js.Value, args []js.Value) any {
	errJSON := func(message string) string {
		b, _ := json.Marshal(map[string]string{"error": message})
		return string(b)
	}
	if len(args) != 3 {
		return errJSON("Invalid input")
	}
	isBytes := func(v js.Value) bool {
		return v.Type() == js.TypeObject && v.InstanceOf(js.Global().Get("Uint8Array"))
	}
	if !js.Global().Get("Array").Call("isArray", args[0]).Bool() ||
		!isBytes(args[1]) || args[2].Type() != js.TypeBoolean {
		return errJSON("Invalid input")
	}
	stages := args[0]
	n := stages.Length()
	if n < 2 || n > 8 {
		return errJSON("Use 2 to 8 browser checkpoints")
	}
	var parsed []ri.Snapshot
	total := 0
	for i := 0; i < n; i++ {
		v := stages.Index(i)
		if !isBytes(v) {
			return errJSON("Invalid input")
		}
		size := v.Length()
		total += size
		if size > ri.MaxBytes || total > 4<<20 {
			return errJSON("Browser input exceeds 4 MiB")
		}
		b := make([]byte, size)
		js.CopyBytesToGo(b, v)
		doc, e := ri.Parse(b)
		if e != nil {
			return errJSON("Invalid checkpoint " + string(rune('0'+i)) + ": " + e.Error())
		}
		parsed = append(parsed, doc)
	}
	var mappings [][]string
	c := args[1]
	if c.Length() > 0 {
		if c.Length() > 1<<20 {
			return errJSON("Contract exceeds 1 MiB")
		}
		b := make([]byte, c.Length())
		js.CopyBytesToGo(b, c)
		m, e := ri.ParseContract(b)
		if e != nil {
			return errJSON(e.Error())
		}
		mappings = m
	}
	report, e := ri.Compare(parsed, ri.Options{Mappings: mappings, RedactPaths: args[2].Bool()})
	if e != nil {
		return errJSON(e.Error())
	}
	b, e := json.Marshal(report)
	if e != nil {
		return errJSON("Unable to encode report")
	}
	return string(b)
}
func main() { f := js.FuncOf(invoke); js.Global().Set("runRelayInvariant", f); select {} }
