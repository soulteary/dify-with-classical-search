// base on: https://github.com/soulteary/dify-simple-rag-with-wp/blob/main/main.go

package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"path"
	"strings"
)

type QueryPayload struct {
	Queries []QueryBody `json:"queries"`
}

type QueryBody struct {
	IndexUID string `json:"indexUid"`
	Q        string `json:"q"`
	Limit    int    `json:"limit"`
	Offset   int    `json:"offset"`
}

type SearchResults struct {
	Results []SearchResult `json:"results"`
}

type SearchResult struct {
	IndexUID string `json:"indexUid"`
	Hits     []struct {
		ID          int      `json:"id"`
		Title       string   `json:"title"`
		Overview    string   `json:"overview"`
		Genres      []string `json:"genres"`
		Poster      string   `json:"poster"`
		ReleaseDate int      `json:"release_date"`
	} `json:"hits"`
	Query              string `json:"query"`
	ProcessingTimeMs   int    `json:"processingTimeMs"`
	Limit              int    `json:"limit"`
	Offset             int    `json:"offset"`
	EstimatedTotalHits int    `json:"estimatedTotalHits"`
}

func GetSearchResult(search string, count int, indexes string, page int, token string) (result SearchResults, err error) {
	client := &http.Client{}

	var queryBody QueryBody
	queryBody.IndexUID = indexes
	queryBody.Q = search
	queryBody.Limit = count
	queryBody.Offset = page

	var queryPayload QueryPayload
	queryPayload.Queries = append(queryPayload.Queries, queryBody)

	payload, err := json.Marshal(queryPayload)
	if err != nil {
		return result, err
	}

	var data = strings.NewReader(string(payload))
	req, err := http.NewRequest("POST", "http://localhost:7700/multi-search", data)
	if err != nil {
		return result, err
	}

	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", token))
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return result, err
	}
	defer resp.Body.Close()

	bodyText, err := io.ReadAll(resp.Body)
	if err != nil {
		return result, err
	}

	err = json.Unmarshal(bodyText, &result)
	if err != nil {
		return result, err
	}
	return result, nil
}

type ExtensionPointRequest struct {
	Point  string `json:"point"`
	Params struct {
		AppID        string                 `json:"app_id"`
		ToolVariable string                 `json:"tool_variable"`
		Inputs       map[string]interface{} `json:"inputs"`
		Query        string                 `json:"query"`
	} `json:"params"`
}

type ExtensionPointResponse struct {
	Result string `json:"result"`
}

func main() {
	log.Fatal(http.ListenAndServe(":8084", http.HandlerFunc(serveDify)))
}

func serveDify(w http.ResponseWriter, r *http.Request) {
	defer func() {
		if err := recover(); err != nil {
			if err == http.ErrAbortHandler {
				panic(err)
			}
			log.Printf("HTTP handler panic: %v", err)
			w.WriteHeader(http.StatusInternalServerError)
		}
	}()
	log.Printf("%s %s", r.Method, r.URL.Path)

	const endpoint = "/new-api-for-dify"
	if r.Method != http.MethodPost {
		notFound(w)
		return
	}
	if r.URL.Path == endpoint+"/" {
		redirectSlash(w, r, endpoint)
		return
	}
	if r.URL.Path != endpoint {
		notFound(w)
		return
	}

	var req ExtensionPointRequest

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		// A decode failure commits the 400 before writing the error object.
		data, _ := json.Marshal(map[string]string{"error": err.Error()})
		w.WriteHeader(http.StatusBadRequest)
		w.Write(data)
		return
	}

	if req.Point == "ping" {
		writeJSON(w, http.StatusOK, ExtensionPointResponse{Result: "pong"})
		return
	}

	if req.Point != "app.external_data_tool.query" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid point"})
		return
	}

	keywords, exist := req.Params.Inputs["keywords"]
	if !exist {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing keyword"})
		return
	}

	s := strings.TrimSpace(fmt.Sprintf("%s", keywords))
	if s == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "empty keyword"})
		return
	}

	movies, err := GetSearchResult(s, 3, "movies", 0, "soulteary")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	var result string
	for _, movie := range movies.Results {
		for _, hit := range movie.Hits {
			result += fmt.Sprintf("- 标题：%s\n", hit.Title)
			result += fmt.Sprintf("- 简介：%s\n\n", hit.Overview)
		}
	}

	writeJSON(w, http.StatusOK, ExtensionPointResponse{Result: result})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	data, err := json.Marshal(v)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	w.Write(data)
}

func notFound(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/plain")
	w.WriteHeader(http.StatusNotFound)
	io.WriteString(w, "404 page not found")
}

// Preserve the query and a reverse proxy's mount point when fixing a slash.
func redirectSlash(w http.ResponseWriter, r *http.Request, target string) {
	u := *r.URL
	u.Path = target
	if prefix := path.Clean(r.Header.Get("X-Forwarded-Prefix")); prefix != "." {
		prefix = strings.Map(func(c rune) rune {
			if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '/' || c == '-' {
				return c
			}
			return -1
		}, prefix)
		u.Path = path.Join("/", prefix, target)
		if strings.HasSuffix(target, "/") && u.Path != "/" {
			u.Path += "/"
		}
	}
	code := http.StatusTemporaryRedirect
	if r.Method == http.MethodGet {
		code = http.StatusMovedPermanently
	}
	http.Redirect(w, r, u.String(), code)
}
