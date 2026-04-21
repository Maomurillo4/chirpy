package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"github.com/Maomurillo4/chirpy/internal/auth"
	"github.com/Maomurillo4/chirpy/internal/database"
	"github.com/google/uuid"
	"github.com/joho/godotenv"
	_ "github.com/lib/pq"
)

type apiConfig struct {
	fileserverHits atomic.Int32
	database       *database.Queries
	platform       string
	secret         string
	apiKey         string
}

type User struct {
	ID        uuid.UUID `json:"id"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	Email     string    `json:"email"`
	RedChirpy bool    `json:"is_chirpy_red"`
}

type Chirp struct {
	ID        uuid.UUID `json:"id"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	Body      string    `json:"body"`
	UserID    uuid.UUID `json:"user_id"`
}

func main() {
	godotenv.Load()
	dbURL := os.Getenv("DB_URL")
	if dbURL == "" {
		log.Fatal("DB_URL must be set")
	}
	db, err := sql.Open("postgres", dbURL)
	if err != nil {
		log.Fatalf("Error opening database: %s", err)
	}
	dbQueries := database.New(db)
	var apiCfg apiConfig
	apiCfg.database = dbQueries
	apiCfg.platform = os.Getenv("PLATFORM")
	apiCfg.secret = os.Getenv("SECRET")
	apiCfg.apiKey = os.Getenv("POLKA_KEY")
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("OK\n"))
	})
	mux.HandleFunc("POST /api/users", apiCfg.createUser)
	mux.HandleFunc("GET /admin/metrics", apiCfg.handlerMetrics)
	mux.HandleFunc("POST /admin/reset", apiCfg.resetMetrics)
	mux.HandleFunc("POST /api/chirps", apiCfg.createChirp)
	mux.HandleFunc("GET /api/chirps", apiCfg.getChirps)
	mux.HandleFunc("GET /api/chirps/{chirpID}", apiCfg.getChirpByID)
	mux.HandleFunc("POST /api/login", apiCfg.checkAuth)
	mux.HandleFunc("POST /api/refresh", apiCfg.checkRefreshToken)
	mux.HandleFunc("POST /api/revoke", apiCfg.revokeRefreshToken)
	mux.HandleFunc("PUT /api/users", apiCfg.updateCredentials)
	mux.HandleFunc("DELETE /api/chirps/{chirpID}", apiCfg.deleteChirp)
	mux.HandleFunc("POST /api/polka/webhooks", apiCfg.chirpUpgrade)
	mux.Handle("/app/", http.StripPrefix("/app/", apiCfg.middlewareMetricsInc(http.FileServer(http.Dir(".")))))
	s := &http.Server{
		Addr:    ":8080",
		Handler: mux,
	}
	s.ListenAndServe()
}

func (cfg *apiConfig) middlewareMetricsInc(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cfg.fileserverHits.Add(1)
		next.ServeHTTP(w, r)
	})
}

func (cfg *apiConfig) handlerMetrics(w http.ResponseWriter, r *http.Request) {
	html := `<html>
  			<body>
    			<h1>Welcome, Chirpy Admin</h1>
    			<p>Chirpy has been visited %d times!</p>
  			</body>
			</html>`
	w.Header().Set("Content-Type", "text/html")
	w.WriteHeader(http.StatusOK)
	fmt.Fprintf(w, html, cfg.fileserverHits.Load())
}

func (cfg *apiConfig) resetMetrics(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	if cfg.platform != "dev" {
		w.WriteHeader(403)
		return
	}
	err := cfg.database.DeleteAllUsers(r.Context())
	if err != nil {
		w.WriteHeader(500)
		return
	}
	w.WriteHeader(http.StatusOK)
	cfg.fileserverHits.Store(0)
}

func respondWithError(w http.ResponseWriter, code int, msg string, err error) {
	if err != nil {
		log.Printf("%s: %s", msg, err)
	}
	type returnVals struct {
		Error string `json:"error"`
	}
	respBody := returnVals{
		Error: msg,
	}

	data, err := json.Marshal(respBody)
	if err != nil {
		log.Printf("Error marshalling JSON: %s", err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	w.Write(data)
}

func respondWithJSON(w http.ResponseWriter, code int, payload any) {
	data, err := json.Marshal(payload)
	if err != nil {
		log.Printf("Error marshalling JSON: %s", err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	w.Write(data)
}

func replaceBadWords(s string) string {
	badWords := []string{"kerfuffle", "sharbert", "fornax"}
	separatedText := []string{}
	for _, w := range strings.Split(s, " ") {
		for _, bw := range badWords {
			if bw == strings.ToLower(w) {
				w = "****"
			}
		}
		separatedText = append(separatedText, w)
	}
	return strings.Join(separatedText, " ")
}

func (cfg *apiConfig) createUser(w http.ResponseWriter, r *http.Request) {
	type parameters struct {
		Password string `json:"password"`
		Email    string `json:"email"`
	}
	params := parameters{}
	decoder := json.NewDecoder(r.Body)
	err := decoder.Decode(&params)
	if err != nil {
		respondWithError(w, 400, "Error decoding parameters", err)
		return
	}

	pass, err := auth.HashPassword(params.Password)
	if err != nil {
		respondWithError(w, 500, "Cannot hash password", err)
		return
	}

	dbUser, err := cfg.database.CreateUser(r.Context(), database.CreateUserParams{
		Email:          params.Email,
		HashedPassword: pass,
	})
	if err != nil {
		respondWithError(w, 500, "Error creating user", err)
		return
	}

	user := User{
		ID:        dbUser.ID,
		CreatedAt: dbUser.CreatedAt,
		UpdatedAt: dbUser.UpdatedAt,
		Email:     dbUser.Email,
		RedChirpy: dbUser.IsChirpyRed,
	}

	respondWithJSON(w, 201, user)
}

func (cfg *apiConfig) createChirp(w http.ResponseWriter, r *http.Request) {
	type parameters struct {
		Body string `json:"body"`
	}

	decoder := json.NewDecoder(r.Body)
	params := parameters{}
	err := decoder.Decode(&params)
	if err != nil {
		respondWithError(w, 400, "Error decoding parameters", err)
		return
	}
	if len(params.Body) > 140 {
		respondWithError(w, 400, "Chirp is too long", nil)
		return
	}
	getToken, err := auth.GetBearerToken(r.Header)
	if err != nil {
		respondWithError(w, 401, "Unable to get token", err)
		return
	}
	userID, err := auth.ValidateJWT(getToken, cfg.secret)
	if err != nil {
		respondWithError(w, 401, "Unauthorized", err)
		return
	}

	dbChirp, err := cfg.database.CreateChirp(r.Context(), database.CreateChirpParams{
		Body:   replaceBadWords(params.Body),
		UserID: userID,
	})
	if err != nil {
		respondWithError(w, 500, "Error creating chirp", err)
		return
	}

	chirp := Chirp{
		ID:        dbChirp.ID,
		CreatedAt: dbChirp.CreatedAt,
		UpdatedAt: dbChirp.UpdatedAt,
		Body:      dbChirp.Body,
		UserID:    dbChirp.UserID,
	}

	respondWithJSON(w, 201, chirp)
}

func (cfg *apiConfig) getChirps(w http.ResponseWriter, r *http.Request) {
	s := r.URL.Query().Get("author_id")
	sortParam := r.URL.Query().Get("sort")
	if s == "" {
		dbChirp, err := cfg.database.GetChirps(r.Context())
		if err != nil {
			respondWithError(w, 500, "Cannot get Chirps", err)
		}

		chirps := []Chirp{}
		for _, i := range dbChirp {
			chirps = append(chirps, Chirp{
				ID:        i.ID,
				CreatedAt: i.CreatedAt,
				UpdatedAt: i.UpdatedAt,
				Body:      i.Body,
				UserID:    i.UserID,
			})
		}
		if sortParam == "desc" {
    		sort.Slice(chirps, func(i, j int) bool {
        		return chirps[i].CreatedAt.After(chirps[j].CreatedAt)
    		})
		}

		respondWithJSON(w, 200, chirps)
		return
	}
	authorID, err := uuid.Parse(s)
	if err != nil {
		respondWithError(w, 400, "Unable to convert ID to UUID", err)
		return
	}
	dbChirp, err := cfg.database.GetAuthorChirps(r.Context(), authorID)
	if err != nil {
		respondWithError(w, 400,"Unable to get Chirps from author", err)
	}
	chirps := []Chirp{}
		for _, i := range dbChirp {
			chirps = append(chirps, Chirp{
				ID:        i.ID,
				CreatedAt: i.CreatedAt,
				UpdatedAt: i.UpdatedAt,
				Body:      i.Body,
				UserID:    i.UserID,
			})
		}
		if sortParam == "desc" {
    		sort.Slice(chirps, func(i, j int) bool {
        		return chirps[i].CreatedAt.After(chirps[j].CreatedAt)
    		})
		}

		respondWithJSON(w, 200, chirps)
}

func (cfg *apiConfig) getChirpByID(w http.ResponseWriter, r *http.Request) {
	parseID, err := uuid.Parse(r.PathValue("chirpID"))
	if err != nil {
		respondWithError(w, 400, "Invalid ID", err)
		return
	}
	dbChirp, err := cfg.database.GetChirp(r.Context(), parseID)
	if err != nil {
		respondWithError(w, 404, "Cannot get Chirp", err)
		return
	}
	chirp := Chirp{
		ID:        dbChirp.ID,
		CreatedAt: dbChirp.CreatedAt,
		UpdatedAt: dbChirp.UpdatedAt,
		Body:      dbChirp.Body,
		UserID:    dbChirp.UserID,
	}

	respondWithJSON(w, 200, chirp)
}

func (cfg *apiConfig) checkAuth(w http.ResponseWriter, r *http.Request) {
	type parameters struct {
		Password string `json:"password"`
		Email    string `json:"email"`
	}
	expiresIn := time.Hour
	params := parameters{}
	decoder := json.NewDecoder(r.Body)
	err := decoder.Decode(&params)
	if err != nil {
		respondWithError(w, 400, "Error decoding parameters", err)
		return
	}
	dbUser, err := cfg.database.GetUserByEmail(r.Context(), params.Email)
	if err != nil {
		respondWithError(w, 401, "Incorrect email or password", err)
		return
	}

	check, err := auth.CheckPasswordHash(params.Password, dbUser.HashedPassword)
	if err != nil {
		respondWithError(w, 401, "Incorrect email or password", err)
		return
	}

	if !check {
		respondWithError(w, 401, "Incorrect email or password", err)
		return
	}

	token, err := auth.MakeJWT(dbUser.ID, cfg.secret, expiresIn)
	if err != nil {
		respondWithError(w, 401, "Unable to create token", err)
		return
	}

	refreshToken, err := cfg.database.CreateRefreshToken(r.Context(), database.CreateRefreshTokenParams{
		Token:  auth.MakeRefreshToken(),
		UserID: dbUser.ID,
	})
	if err != nil {
		respondWithError(w, 400, "Unable to create refresh token", err)
		return
	}

	type loginResponse struct {
		User
		Token        string `json:"token"`
		RefreshToken string `json:"refresh_token"`
	}

	user := loginResponse{
		User: User{
			ID:        dbUser.ID,
			CreatedAt: dbUser.CreatedAt,
			UpdatedAt: dbUser.UpdatedAt,
			Email:     dbUser.Email,
			RedChirpy: dbUser.IsChirpyRed,
		},
		Token:        token,
		RefreshToken: refreshToken.Token,
	}
	respondWithJSON(w, 200, user)
}

func (cfg *apiConfig) checkRefreshToken(w http.ResponseWriter, r *http.Request) {
	expiresIn := time.Hour
	bearer, err := auth.GetBearerToken(r.Header)
	if err != nil {
		respondWithError(w, 401, "Error getting header", err)
		return
	}
	user, err := cfg.database.GetUserFromRefresh(r.Context(), bearer)
	if err != nil {
		respondWithError(w, 401, "Refresh token doesn't exist, or if it's expired or revoked", err)
		return
	}
	accessToken, err := auth.MakeJWT(user.UserID, cfg.secret, expiresIn)
	if err != nil {
		respondWithError(w, 401, "Unable to create token", err)
		return
	}

	type response struct {
		Token string `json:"token"`
	}
	respondWithJSON(w, 200, response{Token: accessToken})
}

func (cfg *apiConfig) revokeRefreshToken(w http.ResponseWriter, r *http.Request) {
	bearer, err := auth.GetBearerToken(r.Header)
	if err != nil {
		respondWithError(w, 401, "Error getting header", err)
		return
	}
	err = cfg.database.RevokeRefreshToken(r.Context(), bearer)
	if err != nil {
		respondWithError(w, 401, "Unable to revoke token", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (cfg *apiConfig) updateCredentials(w http.ResponseWriter, r *http.Request) {
	type parameters struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	token, err := auth.GetBearerToken(r.Header)
	if err != nil {
		respondWithError(w, 401, "Error getting header", err)
		return
	}
	userID, err := auth.ValidateJWT(token, cfg.secret)
	if err != nil {
		respondWithError(w, 401, "Unauthorized", err)
		return
	}
	params := parameters{}
	decoder := json.NewDecoder(r.Body)
	err = decoder.Decode(&params)
	if err != nil {
		respondWithError(w, 400, "Error decoding parameters", err)
		return
	}
	pass, err := auth.HashPassword(params.Password)
	if err != nil {
		respondWithError(w, 500, "Cannot hash password", err)
		return
	}
	user, err := cfg.database.UpdateCredentials(r.Context(), database.UpdateCredentialsParams{
		ID:             userID,
		Email:          params.Email,
		HashedPassword: pass,
	})
	if err != nil {
		respondWithError(w, 400, "Unable to update credentials", err)
		return
	}

	responseUser := User{
		ID:        user.ID,
		CreatedAt: user.CreatedAt,
		UpdatedAt: user.UpdatedAt,
		Email:     user.Email,
		RedChirpy: user.IsChirpyRed,
	}

	respondWithJSON(w, 200, responseUser)
}

func (cfg *apiConfig) deleteChirp(w http.ResponseWriter, r *http.Request) {
	token, err := auth.GetBearerToken(r.Header)
	if err != nil {
		respondWithError(w, 401, "Error getting header", err)
		return
	}
	userID, err := auth.ValidateJWT(token, cfg.secret)
	if err != nil {
		respondWithError(w, 403, "Unauthorized", err)
		return
	}
	chirpID, err := uuid.Parse(r.PathValue("chirpID"))
	if err != nil {
		respondWithError(w, 404, "Invalid ID", err)
		return
	}
	chirp, err := cfg.database.GetChirp(r.Context(), chirpID)
	if err != nil {
		respondWithError(w, 404, "Cannot get Chirps", err)
		return
	}
	if chirp.UserID != userID {
		w.WriteHeader(403)
		return
	}
	err = cfg.database.DeleteChirp(r.Context(), chirpID)
	if err != nil {
		respondWithError(w, 401, "Unable to delete Chirp", err)
		return
	}
	w.WriteHeader(204)
}

func (cfg *apiConfig) chirpUpgrade(w http.ResponseWriter, r *http.Request) {
	apiKey, err := auth.GetAPIKey(r.Header)
	if err != nil {
		respondWithError(w, 401, "Error getting header", err)
		return
	}
	if apiKey != cfg.apiKey {
		w.WriteHeader(401)
		return
	}
	type parameters struct {
		Event string `json:"event"`
		Data  struct {
        	UserID uuid.UUID `json:"user_id"`
    	} `json:"data"`
	}
	params := parameters{}
	decoder := json.NewDecoder(r.Body)
	err = decoder.Decode(&params)
	if err != nil {
		respondWithError(w, 400, "Error decoding parameters", err)
		return
	}
	if params.Event != "user.upgraded" {
		w.WriteHeader(204)
		return
	}
	if params.Event == "user.upgraded" {
		err = cfg.database.ChirpUpgrade(r.Context(), params.Data.UserID)
		if err != nil {
			w.WriteHeader(404)
			return
		}
		w.WriteHeader(204)
		return
	}
}