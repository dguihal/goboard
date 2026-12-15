package backend

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/dguihal/goboard/handlers"
	goboardbackend "github.com/dguihal/goboard/internal/backend"
	goboardcookie "github.com/dguihal/goboard/internal/cookie"
	"github.com/gorilla/mux"
)

var allowedFormats = map[string]bool{
	"xml":  true,
	"tsv":  true,
	"json": true,
	"raw":  true,
}

var knownHeaders = map[string]string{
	"application/xml":  "xml",
	"text/xml":         "xml",
	"application/json": "json",
	"text/tsv":         "tsv",
}

// BackendHandler represents the handler of backend URLs
type BackendHandler struct {
	handlers.GoBoardHandler

	historySize int
}

// NewBackendHandler creates an BackendHandler object
func NewBackendHandler(historySize int, frontLocation string) (b *BackendHandler) {
	b = &BackendHandler{}

	b.SupportedOps = []handlers.SupportedOp{
		{PathBase: "/backend", RestPath: "/backend", Method: "GET", Handler: b.getBackend},          // Get backend (in xml)
		{PathBase: "/backend", RestPath: "/backend/{format}", Method: "GET", Handler: b.getBackend}, // Get backend (in specific format)
		{PathBase: "/post", RestPath: "/post", Method: "POST", Handler: b.post},                     // Post new message
		{PathBase: "/post/", RestPath: "/post/{id}", Method: "GET", Handler: b.getPost},             // Get a specific message (in xml)
		{PathBase: "/post/", RestPath: "/post/{id}/{format}", Method: "GET", Handler: b.getPost},    // Get a specific message (in specific format)
	}

	if location, err := time.LoadLocation(frontLocation); err == nil {
		goboardbackend.TZLocation = location
	} else {
		// Falls back to current Location
		goboardbackend.TZLocation = time.Now().Location()
	}

	b.historySize = historySize
	return
}

func (b *BackendHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {

	for _, op := range b.SupportedOps {
		if r.Method == op.Method && strings.HasPrefix(r.URL.Path, op.PathBase) {
			// Call specific handling method
			op.Handler(w, r)
			return
		}
	}

	// If we are here : not methods has been found (shouldn't happen)
	w.WriteHeader(http.StatusNotFound)
}

func (b *BackendHandler) getBackend(w http.ResponseWriter, r *http.Request) {

	lastStr := r.URL.Query().Get("last")
	last, err := strconv.ParseUint(lastStr, 10, 64)
	if err != nil {
		last = 0
	}

	posts, err := goboardbackend.GetBackend(b.Db, b.historySize, last)

	if err == nil {
		if len(posts) == 0 || posts[0].ID == 0 {
			w.WriteHeader(http.StatusNoContent)
		} else {
			vars := mux.Vars(r)
			format := guessFormat(vars["format"], r.Header.Get("Accept"))

			var data []byte

			switch format {
			case "json":
				data = postsToJSON(posts)
				w.Header().Set("Content-Type", "application/json")
			case "tsv":
				data = postsToTsv(posts)
				w.Header().Set("Content-Type", "text/tab-separated-values")
			default: // "xml" or ""
				data = postsToXML(posts, r.Header.Get("Location"))
				w.Header().Set("Content-Type", "application/xml")
			}

			w.WriteHeader(http.StatusOK)
			if _, err := w.Write(data); err != nil {
				log.Printf("Error writing response: %v", err)
			}
			if _, err := w.Write([]byte("\n")); err != nil {
				log.Printf("Error writing response: %v", err)
			}
		}
	} else {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

// TODO : Manage returning an original posted data for a specific id as text
//
//	Maybe consider allowing this only for admins (not sure it is relevant)
func (b *BackendHandler) getPost(w http.ResponseWriter, r *http.Request) {

	vars := mux.Vars(r)
	idStr := vars["id"]

	id, err := strconv.ParseUint(idStr, 10, 64)

	if err != nil {
		http.Error(w, "Missing required post id as unsigned int PATH variable", http.StatusBadRequest)
		return
	}

	post, err := goboardbackend.GetPost(b.Db, id)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	if post.ID == 0 {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	var data []byte
	format := guessFormat(vars["format"], r.Header.Get("Accept"))
	switch format {
	case "json":
		post.RawMessage = ""
		data, err = json.Marshal(post)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
	case "tsv":
		str := fmt.Sprintf("%d\t%s\t%s\t%s\t%s\n",
			post.ID, post.Time.Format(goboardbackend.PostTimeFormat), post.Info, post.Login, post.Message)
		data = []byte(str)
		w.Header().Set("Content-Type", "text/tab-separated-values")
	case "raw":
		data = []byte(post.RawMessage)
		w.Header().Set("Content-Type", "text/plain")

	default:
		post.RawMessage = ""
		data, err = xml.Marshal(post)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/xml")
	}

	w.WriteHeader(http.StatusOK)
	if _, err := w.Write(data); err != nil {
		log.Printf("Error writing response: %v", err)
	}
}

func (b *BackendHandler) post(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	message, err := goboardbackend.SanitizeAndValidate(r.FormValue("message"))
	// Validation failed
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	rawInfo := r.FormValue("info")
	if len(rawInfo) == 0 {
		rawInfo = r.Header.Get("User-Agent")
	}
	info := goboardbackend.Sanitize(rawInfo)
	login := ""

	for _, c := range r.Cookies() {
		var err error
		if login, err = goboardcookie.LoginForCookie(b.Db, c); err == nil && len(login) > 0 {
			break
		}
	}

	// Build Post object to store
	p := goboardbackend.Post{
		Time:       goboardbackend.PostTime{Time: time.Now()},
		Login:      login,
		Info:       info,
		Message:    message,
		RawMessage: r.FormValue("message"),
	}

	// Try to store it
	if postID, err := goboardbackend.PostMessage(b.Db, p); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	} else {
		w.Header().Set("X-Post-Id", strconv.FormatUint(postID, 10))
		w.WriteHeader(http.StatusNoContent)
	}
}

// Guess backend format to deliver based on :
// - 1/ Explicit format by url parameter
// - 2/ Accept HTTP header : Simplified version
// - 3/ xml by default
func guessFormat(formatAttr string, acceptHeader string) (format string) {
	format = "xml"

	if allowedFormats[formatAttr] {
		format = formatAttr
	} else {
		var indexes = make([]int, len(knownHeaders))
		var keys = make([]string, len(knownHeaders))

		i := 0
		for k := range knownHeaders {
			indexes[i] = strings.Index(acceptHeader, k)
			keys[i] = k
			i++
		}

		// Find lowest non null
		minIndex := 0
		minVal := indexes[0]

		for i = 1; i < len(indexes); i++ {
			if indexes[i] >= 0 && (minVal < 0 || indexes[i] < minVal) {
				minVal = indexes[i]
				minIndex = i
			}
		}

		if minVal >= 0 { // At least one match found
			format = knownHeaders[keys[minIndex]]
		}
	}

	return
}

func postsToXML(posts []goboardbackend.Post, backendLocation string) []byte {
	var b = goboardbackend.Board{}
	var outputBuffer bytes.Buffer

	outputBuffer.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n")

	if (len(backendLocation)) > 0 {
		b.Site = "http://" + backendLocation
	} else {
		b.Site = "http://localhost"
	}

	postCount := 0
	for i := range posts {
		p := &posts[i]
		if p.ID == 0 {
			break
		}
		p.RawMessage = "" // Don't print rawData field
		postCount++
	}

	b.Posts = posts[:postCount]

	s, err := xml.Marshal(b)
	if err != nil {
		return []byte(err.Error())
	}
	outputBuffer.Write(s)

	return outputBuffer.Bytes()
}

func postsToJSON(posts []goboardbackend.Post) []byte {
	var b = goboardbackend.Board{}
	b.Site = "http://localhost"

	var i int
	var p goboardbackend.Post
	for i, p = range posts {
		if p.ID == 0 {
			i--
			break
		}
		posts[i].RawMessage = "" // Don't print rawData field
	}

	b.Posts = posts[:(i + 1)]

	s, err := json.Marshal(b)
	if err != nil {
		return []byte(err.Error())
	}
	return s
}

func postsToTsv(posts []goboardbackend.Post) []byte {
	var b bytes.Buffer
	var timeText []byte

	// TSV Backend is from oldest to latests
	reverse := make([]goboardbackend.Post, len(posts))
	j := 0
	for i := len(posts) - 1; i >= 0; i-- {
		if posts[i].ID > 0 {
			reverse[j] = posts[i]
			j++
		}
	}

	for _, p := range reverse {
		if p.ID == 0 {
			break
		}

		var err error
		if timeText, err = p.Time.MarshalText(); err != nil {
			timeText = []byte("")
		}
		fmt.Fprintf(&b, "%d\t%s\t%s\t%s\t%s\n",
			p.ID, timeText, p.Info, p.Login, p.Message)
	}
	return b.Bytes()
}
