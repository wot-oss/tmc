package jwt

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"

	httptmc "github.com/wot-oss/tmc/internal/app/http"
	"github.com/wot-oss/tmc/internal/app/http/auth"
	"github.com/wot-oss/tmc/internal/app/http/server"
	"github.com/wot-oss/tmc/internal/model"
	"github.com/wot-oss/tmc/internal/utils"

	"github.com/golang-jwt/jwt/v5"
)

var jwksKeyFunc jwt.Keyfunc
var jwtServiceID string
var scopesFromWhitelist []string
var scopesPrefix string

// GetMiddleware starts a go routine that periodically fetches the JWKS
// key set and returns a middleware that uses that keyset to validate a
// token
func GetMiddleware(opts JWTValidationOpts) server.MiddlewareFunc {
	jwksKeyFunc = startJWKSFetch(opts).Keyfunc
	jwtServiceID = opts.JWTServiceID
	if opts.ScopesPrefix != "" {
		scopesPrefix = opts.ScopesPrefix + "."
	} else {
		scopesPrefix = ""
	}
	if err := auth.InitializeAccessControl(opts.WhitelistFile); err != nil {
		utils.GetLogger(context.Background(), "jwt.validation.init").Warn("failed to initialize access control", "error", err)
	}
	whitelistContent, err := os.ReadFile(opts.WhitelistFile)
	if err != nil {
		utils.GetLogger(context.Background(), "jwt.validation.init").Warn("failed to read whitelist file", "error", err)
	}
	scopes, err := auth.LoadScopesFromJSON(whitelistContent)
	if err != nil {
		utils.GetLogger(context.Background(), "jwt.validation.init").Warn("failed to load scopes from whitelist", "error", err)
	}
	scopesFromWhitelist = scopes.AllowedScopes
	return jwtValidationMiddleware
}

func jwtValidationMiddleware(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// existing scopes in ctx is the only hint for a protected endpoint
		scopes := extractAuthScopes(r)
		if scopes != nil {
			log := utils.GetLogger(r.Context(), "jwt.validation.middleware").With("authentication", true)
			log.Debug("jwt: protected endpoint:", "path", r.URL)
			// protected endpoint, check for bearer tokenString in header
			tokenString, err := extractBearerToken(r)
			if err != nil {
				log.Warn("failed to extract token", "error", err)
				httptmc.HandleErrorResponse(w, r, httptmc.NewUnauthorizedError(nil, "%v", err.Error()))
				return
			}
			// got token, validate it
			var token *jwt.Token
			if token, err = jwt.ParseWithClaims(tokenString, jwt.MapClaims{}, jwksKeyFunc); err != nil {
				log.Warn("token validation failed", "error", err)
				httptmc.HandleErrorResponse(w, r, httptmc.NewUnauthorizedError(nil, "%v", err.Error()))
				return
			}

			// Validate audience claim
			if err := validateAudClaim(token); err != nil {
				log.Warn("audience validation failed", "error", err)
				httptmc.HandleErrorResponse(w, r, httptmc.NewUnauthorizedError(nil, "%v", err.Error()))
				return
			}

			scopes, err := getScopesFromToken(token, nil)
			if err != nil {
				log.Warn("failed to get scopes from token", "error", err)
				httptmc.HandleErrorResponse(w, r, httptmc.NewUnauthorizedError(nil, "%v", err.Error()))
				return
			}
			_, err = getAuthStatus(r, scopes)
			if err != nil {
				log.Warn("the user doesn't have access rights for the requested endpoint", "error", err)
				httptmc.HandleErrorResponse(w, r, httptmc.NewUnauthorizedError(nil, "%v", err.Error()))
				return
			}
		}
		h.ServeHTTP(w, r)
	})
}

var extractAuthScopes = func(r *http.Request) any {
	return r.Context().Value(server.BearerAuthScopes)
}

var ErrTokenNotFound = errors.New("'Authorization' header does not contain a bearer token")

var extractBearerToken = func(r *http.Request) (string, error) {
	// get header and extract token string
	header := r.Header.Get("Authorization")
	parts := strings.Split(header, " ")

	if len(parts) != 2 || parts[0] != "Bearer" {
		return "", ErrTokenNotFound
	}

	token := parts[1]
	return token, nil
}

var ErrInvalidAudClaim = errors.New("claim 'aud' did not contain valid service id")
var ErrToken = errors.New("token fields do not match the expected values")

func validateAudClaim(token *jwt.Token) error {
	audClaims, err := token.Claims.GetAudience()
	if err != nil {
		return err
	}
	for _, audClaim := range audClaims {
		if audClaim == jwtServiceID {
			return nil
		}
	}
	return ErrInvalidAudClaim
}

func getScopesFromToken(token *jwt.Token, signingKey []byte) ([]string, error) {
	if claims, ok := token.Claims.(jwt.MapClaims); ok && token.Valid {
		scopeInterface, exists := claims["scope"]
		if !exists {
			return nil, fmt.Errorf("scope claim not found in token")
		}
		var scopes []string
		switch v := scopeInterface.(type) {
		case []string:
			scopes = v
		case []interface{}:
			for _, item := range v {
				if str, ok := item.(string); ok {
					scopes = append(scopes, str)
				} else {
					return nil, fmt.Errorf("scope item is not a string, got type %T", item)
				}
			}
		default:
			return nil, fmt.Errorf("scope claim has unexpected type %T", scopeInterface)
		}

		return scopes, nil
	} else {
		return nil, fmt.Errorf("claims type assertion failed")
	}
}

// extractNamespaceFromScope returns the <namespace> segment of a scope in the format
// "[<prefix>.]tmc.ns.<namespace>.<operation>". The configured scopes prefix is stripped
// first, so the segment index is the same whether or not a prefix is in use.
func extractNamespaceFromScope(scope string) (string, bool) {
	parts := strings.Split(strings.TrimPrefix(scope, scopesPrefix), ".")
	if len(parts) < 4 {
		return "", false
	}
	return parts[2], true
}

func isNamespaceFilteredListing(resource string) bool {
	return resource == "inventory" || resource == "authors" || resource == "manufacturers" || resource == "mpns"
}

// isAttachmentResource reports whether resource is a top-level path whose first path
// segment after it is the namespace (author) and which hosts attachments.
func isAttachmentResource(resource string) bool {
	return resource == "authors" || resource == "manufacturers" || resource == "mpns"
}

// hasAttachmentsSegment reports whether the path addresses an attachment, i.e. contains an
// ".attachments" segment after the resource and namespace, e.g.
// thing-models/<author>/<mfr>/<mpn>/<version>/.attachments/<file> or authors/<author>/.attachments/<file>.
func hasAttachmentsSegment(pathParts []string) bool {
	for _, part := range pathParts[min(2, len(pathParts)):] {
		if part == ".attachments" {
			return true
		}
	}
	return false
}

// isCollectionPath reports whether the path addresses the top-level collection itself (e.g. /authors),
// as opposed to a namespaced resource below it.
func isCollectionPath(pathParts []string) bool {
	return len(pathParts) == 1 || (len(pathParts) == 2 && pathParts[1] == "")
}

func getAuthStatus(r *http.Request, scopes []string) (bool, error) {
	pathParts := strings.Split(r.URL.Path[1:], "/")
	if pathParts[0] == ".completions" {
		return true, nil
	}
	if len(scopesFromWhitelist) > 0 {
		scopes = append(scopes, scopesFromWhitelist...)
	}

	namespaceFromPath := namespaceFromRequestPath(pathParts)

	if isNamespaceFilteredListing(pathParts[0]) && isCollectionPath(pathParts) && r.Method == "GET" {
		allowed, handled := authorizeNamespaceListing(r, scopes)
		if handled {
			return allowed, nil
		}
	}

	for _, scope := range scopes {
		allowed, err := authorizeScope(r, pathParts, namespaceFromPath, scope)
		if err != nil || allowed {
			return allowed, err
		}
	}
	return false, fmt.Errorf("user does not have access to this resource")
}

func namespaceFromRequestPath(pathParts []string) string {
	if len(pathParts) <= 1 {
		return ""
	}
	if pathParts[1] == ".latest" || pathParts[1] == ".tmName" {
		if len(pathParts) > 2 {
			return pathParts[2]
		}
		return ""
	}
	return pathParts[1]
}

func authorizeNamespaceListing(r *http.Request, scopes []string) (allowed, handled bool) {
	var allowedNamespaces []string
	for _, scope := range scopes {
		if scope == scopesPrefix+"tmc.admin" {
			return true, true
		}
		if strings.HasPrefix(scope, scopesPrefix+"tmc.ns.") && strings.HasSuffix(scope, ".read") {
			if namespace, ok := extractNamespaceFromScope(scope); ok {
				allowedNamespaces = append(allowedNamespaces, namespace)
			}
		}
	}
	if len(allowedNamespaces) == 0 {
		return false, false
	}
	ctx := context.WithValue(r.Context(), httptmc.ContextKeyBearerAuthNamespaces, allowedNamespaces)
	*r = *r.WithContext(ctx)
	return true, true
}

func authorizeScope(r *http.Request, pathParts []string, namespaceFromPath, scope string) (bool, error) {
	if authorizeBuiltInScope(r, pathParts[0], scope) {
		return true, nil
	}
	if !strings.HasPrefix(scope, scopesPrefix+"tmc.ns.") {
		return false, nil
	}
	namespaceFromScope, ok := extractNamespaceFromScope(scope)
	if !ok {
		return false, fmt.Errorf("scope '%s' malformed: expected format 'tmc.ns.<namespace>.<operation>'", scope)
	}
	if namespaceFromPath == "" && r.Method == "POST" && pathParts[0] == "thing-models" && strings.HasSuffix(scope, ".write") {
		return authorizeThingModelImport(r, namespaceFromScope)
	}
	if !namespaceAllowsPath(namespaceFromPath, namespaceFromScope, pathParts[0]) {
		return false, nil
	}
	return namespaceAllowsMethod(r.Method, scope, pathParts)
}

func authorizeBuiltInScope(r *http.Request, resource, scope string) bool {
	if scope == scopesPrefix+"tmc.admin" {
		return true
	}
	if r.Method != "GET" {
		return false
	}
	return (scope == scopesPrefix+"tmc.repos.read" && resource == "repos") ||
		(scope == scopesPrefix+"tmc.internal.read" && resource == "info") ||
		(scope == scopesPrefix+"tmc.health.read" && resource == "healthz")
}

func authorizeThingModelImport(r *http.Request, namespace string) (bool, error) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return false, err
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	var tm model.ThingModel
	if err := json.Unmarshal(body, &tm); err != nil {
		return false, err
	}
	author := utils.SanitizeName(tm.Author.Name)
	if strings.EqualFold(author, utils.SanitizeName(namespace)) || namespace == "*" {
		r.Body = io.NopCloser(bytes.NewReader(body))
		return true, nil
	}
	return false, fmt.Errorf("user cannot import thing models into this namespace: %s", tm.Author.Name)
}

func namespaceAllowsPath(namespaceFromPath, namespaceFromScope string, resource string) bool {
	namespaceMatches := strings.EqualFold(utils.SanitizeName(namespaceFromPath), utils.SanitizeName(namespaceFromScope))
	namespaceMatches = namespaceMatches || namespaceFromScope == "*"
	validResource := resource == "thing-models" || resource == "inventory" || isAttachmentResource(resource)
	return namespaceMatches && validResource
}

func namespaceAllowsMethod(method, scope string, pathParts []string) (bool, error) {
	if strings.HasSuffix(scope, ".read") && method == "GET" {
		return true, nil
	}
	if strings.HasSuffix(scope, ".write") && (method == "POST" || method == "PUT") {
		return true, nil
	}
	if strings.HasSuffix(scope, "attachments.delete") && method == "DELETE" && hasAttachmentsSegment(pathParts) {
		return true, nil
	}
	if strings.HasSuffix(scope, "thingmodels.delete") && method == "DELETE" && pathParts[0] == "thing-models" && !hasAttachmentsSegment(pathParts) {
		return true, nil
	}
	return false, nil
}
