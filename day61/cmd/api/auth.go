package main

import (
	"net/http"
	"time"

	"addis-eats-api/internal/auth"
	"addis-eats-api/internal/validator"
)

// loginHandler authenticates a user by phone and password and issues an access + rotating refresh token pair.
func (app *application) loginHandler(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Phone    string `json:"phone"`
		Password string `json:"password"`
	}
	if err := app.readJSON(w, r, &input); err != nil {
		app.handleError(w, r, err)
		return
	}

	v := validator.New()
	v.Check(validator.NotBlank(input.Phone), "phone", "must not be blank")
	v.Check(validator.NotBlank(input.Password), "password", "must not be blank")
	if !v.Valid() {
		app.handleError(w, r, v.Err())
		return
	}

	u, err := app.users.Authenticate(input.Phone, input.Password)
	if err != nil {
		app.handleError(w, r, err)
		return
	}

	pair, err := app.issueTokenPair(u.ID, u.Role)
	if err != nil {
		app.handleError(w, r, err)
		return
	}

	headers := http.Header{"Cache-Control": []string{"no-store"}}
	app.ok(w, r, envelope{"auth": pair}, headers)
}

// refreshHandler consumes a single-use refresh token and rotates a brand new token pair.
func (app *application) refreshHandler(w http.ResponseWriter, r *http.Request) {
	var input struct {
		RefreshToken string `json:"refresh_token"`
	}
	if err := app.readJSON(w, r, &input); err != nil {
		app.handleError(w, r, err)
		return
	}

	v := validator.New()
	v.Check(validator.NotBlank(input.RefreshToken), "refresh_token", "must not be blank")
	if !v.Valid() {
		app.handleError(w, r, v.Err())
		return
	}

	rec, err := app.refreshTokens.Consume(input.RefreshToken)
	if err != nil {
		app.handleError(w, r, err)
		return
	}

	pair, err := app.issueTokenPair(rec.UserID, rec.Role)
	if err != nil {
		app.handleError(w, r, err)
		return
	}

	headers := http.Header{"Cache-Control": []string{"no-store"}}
	app.ok(w, r, envelope{"auth": pair}, headers)
}

func (app *application) issueTokenPair(userID, role string) (auth.TokenPair, error) {
	accessToken, err := app.tokens.IssueAccessToken(userID, role)
	if err != nil {
		return auth.TokenPair{}, err
	}

	rawRefresh, refreshHash, err := auth.GenerateRefreshToken()
	if err != nil {
		return auth.TokenPair{}, err
	}

	expiresAt := time.Now().UTC().Add(app.tokens.RefreshTTL())
	if err := app.refreshTokens.Save(refreshHash, userID, role, expiresAt); err != nil {
		return auth.TokenPair{}, err
	}

	return auth.TokenPair{
		AccessToken:  accessToken,
		RefreshToken: rawRefresh,
		TokenType:    "Bearer",
		ExpiresIn:    app.tokens.AccessTTLSeconds(),
	}, nil
}
