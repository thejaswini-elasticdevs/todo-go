package main

import (
	"encoding/json"
	"html/template"
	"log"
	"net/http"
	"os"
	"sort"
	"strconv"
	"sync"
)

type Todo struct {
	ID   int    `json:"id"`
	Text string `json:"text"`
	Done bool   `json:"done"`
}

type Store struct {
	mu     sync.Mutex
	path   string
	nextID int
	Todos  map[int]*Todo
}

func NewStore(path string) *Store {
	s := &Store{path: path, Todos: make(map[int]*Todo), nextID: 1}
	s.load()
	return s
}

func (s *Store) load() {
	data, err := os.ReadFile(s.path)
	if err != nil {
		return
	}
	var list []*Todo
	if err := json.Unmarshal(data, &list); err != nil {
		return
	}
	for _, t := range list {
		s.Todos[t.ID] = t
		if t.ID >= s.nextID {
			s.nextID = t.ID + 1
		}
	}
}

func (s *Store) save() {
	list := s.sortedList()
	data, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		log.Println("marshal error:", err)
		return
	}
	if err := os.WriteFile(s.path, data, 0644); err != nil {
		log.Println("write error:", err)
	}
}

func (s *Store) sortedList() []*Todo {
	list := make([]*Todo, 0, len(s.Todos))
	for _, t := range s.Todos {
		list = append(list, t)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].ID < list[j].ID })
	return list
}

func (s *Store) Add(text string) *Todo {
	s.mu.Lock()
	defer s.mu.Unlock()
	t := &Todo{ID: s.nextID, Text: text, Done: false}
	s.Todos[t.ID] = t
	s.nextID++
	s.save()
	return t
}

func (s *Store) Toggle(id int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if t, ok := s.Todos[id]; ok {
		t.Done = !t.Done
		s.save()
	}
}

func (s *Store) Delete(id int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.Todos, id)
	s.save()
}

func (s *Store) List() []*Todo {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sortedList()
}

var (
	store *Store
	tmpl  *template.Template
)

type pageData struct {
	Todos      []*Todo
	Total      int
	Remaining  int
}

func indexHandler(w http.ResponseWriter, r *http.Request) {
	todos := store.List()
	remaining := 0
	for _, t := range todos {
		if !t.Done {
			remaining++
		}
	}
	data := pageData{Todos: todos, Total: len(todos), Remaining: remaining}
	if err := tmpl.ExecuteTemplate(w, "index.html", data); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func addHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	text := r.FormValue("text")
	if text != "" {
		store.Add(text)
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func toggleHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	id, err := strconv.Atoi(r.FormValue("id"))
	if err == nil {
		store.Toggle(id)
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func deleteHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	id, err := strconv.Atoi(r.FormValue("id"))
	if err == nil {
		store.Delete(id)
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func main() {
	var err error
	tmpl, err = template.ParseGlob("templates/*.html")
	if err != nil {
		log.Fatal(err)
	}

	if err := os.MkdirAll("data", 0755); err != nil {
		log.Fatal(err)
	}
	store = NewStore("data/todos.json")

	mux := http.NewServeMux()
	mux.HandleFunc("/", indexHandler)
	mux.HandleFunc("/add", addHandler)
	mux.HandleFunc("/toggle", toggleHandler)
	mux.HandleFunc("/delete", deleteHandler)
	mux.Handle("/static/", http.StripPrefix("/static/", http.FileServer(http.Dir("static"))))

	port := os.Getenv("PORT")
	if port == "" {
		port = "4000"
	}
	addr := "127.0.0.1:" + port
	log.Println("listening on", addr)
	if err := logenListen(addr, mux); err != nil {
		log.Fatal(err)
	}
}


// logenListen lets Logen's local preview override the bind port via $PORT while
// keeping the app's own default when run standalone. Injected by Logen.
func logenListen(defaultAddr string, h http.Handler) error {
	if p := os.Getenv("PORT"); p != "" {
		return http.ListenAndServe(":"+p, h)
	}
	return http.ListenAndServe(defaultAddr, h)
}
