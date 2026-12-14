package main

import (
	"net/http"
)

type server struct {
	addr string
}

func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		switch r.URL.Path {
		case "/":
			w.Write([]byte("index Page "))
			return
		case "/about":
			w.Write([]byte("about Page "))
			return
		case "/users":
			w.Write([]byte("users Page "))
			return
		default:
			http.NotFound(w, r)
		}
	}
}
func main() {
	s := &server{addr: ":8080"}
	err := http.ListenAndServe(s.addr, s)
	if err != nil {
		panic(err)
	}
}
