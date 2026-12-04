// The Wails runtime binds the Go methods on `window.go` before the app starts;
// a test stands in for it with a stub.
interface Window {
    go?: object;
}
