package platforms

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/aeon022/postctl/internal/config"
	"github.com/aeon022/postctl/internal/models"
	"github.com/aeon022/postctl/internal/store"
)

type FacebookPlatform struct {
	store     *store.SQLiteStore
	appID     string
	appSecret string
	pageID    string
	client    *http.Client
	baseURL   string // Graph API root; tests point it at httptest
}

func NewFacebookPlatform(s *store.SQLiteStore, appID, appSecret, pageID string) *FacebookPlatform {
	return &FacebookPlatform{
		store:     s,
		appID:     appID,
		appSecret: appSecret,
		pageID:    pageID,
		client:    &http.Client{Timeout: 20 * time.Second},
		baseURL:   "https://graph.facebook.com/v19.0",
	}
}

func (f *FacebookPlatform) Name() string {
	return models.PlatformFacebook
}

func (f *FacebookPlatform) IsAuthenticated(ctx context.Context) bool {
	_, _, _, err := f.store.GetToken(ctx, models.PlatformFacebook)
	return err == nil
}

// Auth startet den OAuth Flow für Facebook via StartCallbackServerTLS (HTTPS)
func (f *FacebookPlatform) Auth(ctx context.Context) error {
	if tok := config.ActiveConfig.Facebook.PageToken; tok != "" && f.pageID != "" {
		return f.useStaticPageToken(ctx, tok)
	}
	if f.appID == "" || f.appSecret == "" || f.pageID == "" {
		if config.ActiveConfig.Defaults.Language == "de" {
			return fmt.Errorf("Facebook-Konfiguration fehlt! Bitte folge diesen Schritten:\n" +
				"  1. Gehe zum Meta Developer Portal unter https://developers.facebook.com\n" +
				"  2. Erstelle eine App: Klicke \"App erstellen\" und wähle ganz unten die Option \"Eine App ohne Anwendungsfall erstellen\" (Create an app without a use case).\n" +
				"  3. Gehe im App-Dashboard links auf \"Anwendungsfälle\" (Use Cases) -> wähle den Anwendungsfall **\"Alles auf deiner Seite verwalten\"** (das mit dem Flaggen-Icon).\n" +
				"  4. Klicke dort auf **\"Anpassen\"** (Customize).\n" +
				"     -> WICHTIG: Scrolle in der Liste nach unten und klicke neben **\"pages_manage_posts\"** und **\"pages_read_engagement\"** auf **\"Hinzufügen\"** (Add)!\n" +
				"     -> Trage unter \"Redirect-URI\" die Adresse \"https://localhost:8753/callback\" ein.\n" +
				"  5. HINWEIS: Du musst die App **NICHT** zur App-Review einreichen (Veröffentlichen/App-Review ignorieren). Solange du Admin bist, funktioniert es im Entwicklungsmodus direkt.\n" +
				"  6. Trage deine App-Daten und die Facebook-Page-ID im Terminal ein:\n" +
				"     postctl config set facebook.app_id \"DEINE_APP_ID\"\n" +
				"     postctl config set facebook.app_secret \"DEIN_APP_SECRET\"\n" +
				"     postctl config set facebook.page_id \"DEINE_PAGE_ID\"\n" +
				"  7. Führe danach die Authentifizierung erneut aus.")
		}
		return fmt.Errorf("Facebook configuration is missing! Please follow these steps:\n" +
			"  1. Go to Meta Developer Portal at https://developers.facebook.com\n" +
			"  2. Create an app: Click \"Create App\" and select the option at the bottom: \"Create an app without a use case\".\n" +
			"  3. Go to the App Dashboard, click \"Use Cases\" in the left sidebar, and select **\"Manage everything on your Page\"** (with the Flag icon).\n" +
			"  4. Click **\"Customize\"**.\n" +
			"     -> IMPORTANT: Scroll down the list of permissions and click **\"Add\"** next to **\"pages_manage_posts\"** and **\"pages_read_engagement\"**!\n" +
			"     -> Set Redirect URI to \"https://localhost:8753/callback\".\n" +
			"  5. NOTE: You do **NOT** need to submit for App Review or verify your business. As long as you are the developer/admin, it works immediately in Development Mode.\n" +
			"  6. Configure postctl in your terminal:\n" +
			"     postctl config set facebook.app_id \"YOUR_APP_ID\"\n" +
			"     postctl config set facebook.app_secret \"YOUR_APP_SECRET\"\n" +
			"     postctl config set facebook.page_id \"YOUR_PAGE_ID\"\n" +
			"  7. Run the authentication command again.")
	}

	state := GenerateState()
	redirectURI := "https://localhost:8753/callback"
	scopes := "pages_manage_posts,pages_read_engagement,pages_show_list"

	authURL := fmt.Sprintf(
		"https://www.facebook.com/v19.0/dialog/oauth?client_id=%s&redirect_uri=%s&state=%s&scope=%s",
		url.QueryEscape(f.appID),
		url.QueryEscape(redirectURI),
		url.QueryEscape(state),
		url.QueryEscape(scopes),
	)

	if config.ActiveConfig.Defaults.Language == "de" {
		fmt.Println()
		fmt.Println("--------------------------------------------------------------------------------")
		fmt.Println("WICHTIG VOR DEM LOGIN:")
		fmt.Println("Stelle sicher, dass du im Meta-Dashboard unter 'Anwendungsfälle' -> 'Alles auf deiner Seite verwalten' -> 'Anpassen'")
		fmt.Println("folgende Berechtigungen hinzugefügt hast:")
		fmt.Println("  - pages_manage_posts     [Hinzugefügt]")
		fmt.Println("  - pages_read_engagement  [Hinzugefügt]")
		fmt.Println("Ohne diese Berechtigungen bricht der Facebook-Login mit 'Invalid Scopes' ab!")
		fmt.Println("App-Review / Veröffentlichung kannst du ignorieren - das ist für dich nicht nötig.")
		fmt.Println("--------------------------------------------------------------------------------")
		fmt.Println()
	} else {
		fmt.Println()
		fmt.Println("--------------------------------------------------------------------------------")
		fmt.Println("IMPORTANT BEFORE LOGGING IN:")
		fmt.Println("Make sure you have added the following permissions in the Meta Dashboard under")
		fmt.Println("'Use Cases' -> 'Manage everything on your Page' -> 'Customize':")
		fmt.Println("  - pages_manage_posts     [Added]")
		fmt.Println("  - pages_read_engagement  [Added]")
		fmt.Println("Without these permissions, the Facebook login will fail with 'Invalid Scopes'!")
		fmt.Println("You can ignore App Review / verification - it is not needed for developer use.")
		fmt.Println("--------------------------------------------------------------------------------")
		fmt.Println()
	}

	fmt.Println("Öffne den Browser für die Facebook-Authentifizierung...")
	fmt.Printf("Falls der Browser sich nicht öffnet, klicke auf diesen Link:\n\n%s\n\n", authURL)

	if err := OpenBrowser(authURL); err != nil {
		// Nicht-kritisch
	}

	// HTTPS Callback Server starten
	code, err := StartCallbackServerTLS(state, 3*time.Minute)
	if err != nil {
		return fmt.Errorf("callback server error: %w", err)
	}

	return f.exchangeCodeForPageToken(ctx, code, redirectURI)
}

func (f *FacebookPlatform) exchangeCodeForPageToken(ctx context.Context, code, redirectURI string) error {
	// 1. User Access Token holen
	tokenURL := fmt.Sprintf(
		f.baseURL+"/oauth/access_token?client_id=%s&redirect_uri=%s&client_secret=%s&code=%s",
		url.QueryEscape(f.appID),
		url.QueryEscape(redirectURI),
		url.QueryEscape(f.appSecret),
		url.QueryEscape(code),
	)

	resp, err := f.client.Get(tokenURL)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("user token exchange failed (status %d): %s", resp.StatusCode, string(body))
	}

	var userTokenResp struct {
		AccessToken string `json:"access_token"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&userTokenResp); err != nil {
		return err
	}

	// 2. Long-lived User Access Token generieren
	longLivedUserURL := fmt.Sprintf(
		f.baseURL+"/oauth/access_token?grant_type=fb_exchange_token&client_id=%s&client_secret=%s&fb_exchange_token=%s",
		url.QueryEscape(f.appID),
		url.QueryEscape(f.appSecret),
		url.QueryEscape(userTokenResp.AccessToken),
	)

	llResp, err := f.client.Get(longLivedUserURL)
	if err != nil {
		return err
	}
	defer llResp.Body.Close()

	if llResp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(llResp.Body)
		return fmt.Errorf("long lived user token exchange failed: %s", string(body))
	}

	var llUserTokenResp struct {
		AccessToken string `json:"access_token"`
	}

	if err := json.NewDecoder(llResp.Body).Decode(&llUserTokenResp); err != nil {
		return err
	}

	// 3. Page Access Token für pageID holen
	accountsURL := fmt.Sprintf(
		f.baseURL+"/me/accounts?fields=id,name,username,access_token&access_token=%s",
		url.QueryEscape(llUserTokenResp.AccessToken),
	)

	accResp, err := f.client.Get(accountsURL)
	if err != nil {
		return err
	}
	defer accResp.Body.Close()

	if accResp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(accResp.Body)
		return fmt.Errorf("fetch page accounts failed: %s", string(body))
	}

	var accountsResp struct {
		Data []struct {
			ID          string   `json:"id"`
			AccessToken string   `json:"access_token"`
			Name        string   `json:"name"`
			Username    string   `json:"username"`
			Tasks       []string `json:"tasks"`
		} `json:"data"`
	}

	if err := json.NewDecoder(accResp.Body).Decode(&accountsResp); err != nil {
		return err
	}

	var pageToken string
	var availablePages []string
	for _, acc := range accountsResp.Data {
		availablePages = append(availablePages, fmt.Sprintf("  - %s (ID: %s)", acc.Name, acc.ID))
		// page_id may be the numeric id, the vanity name (facebook.com/<name>) or the page name
		if acc.ID == f.pageID || strings.EqualFold(acc.Username, f.pageID) || strings.EqualFold(acc.Name, f.pageID) {
			pageToken = acc.AccessToken
			if acc.ID != f.pageID { // remember the numeric id: the feed endpoints need it
				f.pageID = acc.ID
				config.ActiveConfig.Facebook.PageID = acc.ID
				_ = config.SaveConfig()
			}
		}
	}

	if pageToken == "" {
		pagesList := strings.Join(availablePages, "\n")
		if config.ActiveConfig.Defaults.Language == "de" {
			if len(availablePages) == 0 {
				return fmt.Errorf("die Page-ID %s wurde nicht gefunden. Es wurden keine Facebook-Seiten für dein Konto gefunden. Stelle sicher, dass du Administrator von mindestens einer Facebook-Seite bist.", f.pageID)
			}
			return fmt.Errorf("die konfigurierte Page-ID %s wurde in deinem Konto nicht gefunden!\n\n"+
				"Mögliche Ursache: Du hast versehentlich die App-ID als Page-ID eingetragen.\n\n"+
				"Unter deinem Facebook-Konto wurden folgende Seiten gefunden:\n%s\n\n"+
				"Bitte setze die korrekte Page-ID mit:\n"+
				"  postctl config set facebook.page_id \"DEINE_SEITEN_ID\"\n\n"+
				"Und führe danach den Login-Befehl erneut aus.", f.pageID, pagesList)
		}
		if len(availablePages) == 0 {
			return fmt.Errorf("page ID %s not found. No Facebook Pages were found under your account. Make sure you are an administrator of at least one Facebook Page.", f.pageID)
		}
		return fmt.Errorf("the configured Page ID %s was not found under your account!\n\n"+
			"Likely cause: You entered the App ID as the Page ID by accident.\n\n"+
			"The following Pages were found under your Facebook account:\n%s\n\n"+
			"Please set the correct Page ID using:\n"+
			"  postctl config set facebook.page_id \"YOUR_PAGE_ID\"\n\n"+
			"And run the login command again.", f.pageID, pagesList)
	}

	// Page Token läuft dauerhaft (never expires) bei long-lived User Token
	err = f.store.SaveToken(ctx, models.PlatformFacebook, pageToken, "", nil)
	if err != nil {
		return fmt.Errorf("save page token: %w", err)
	}

	return nil
}

func (f *FacebookPlatform) getPageToken(ctx context.Context) (string, error) {
	token, _, _, err := f.store.GetToken(ctx, models.PlatformFacebook)
	if err != nil {
		return "", err
	}
	return token, nil
}

func (f *FacebookPlatform) UploadImage(ctx context.Context, path string) (string, error) {
	// Nicht separat benötigt, wir laden Bilder direkt mit dem Foto-Post hoch
	return "", nil
}

// Post veröffentlicht einen Feed-Beitrag (oder Foto) auf der konfigurierten Facebook-Seite
func (f *FacebookPlatform) Post(ctx context.Context, post *models.Post) (string, error) {
	token, err := f.getPageToken(ctx)
	if err != nil {
		return "", err
	}

	postBody := post.Body
	if postBody == "" && len(post.Tweets) > 0 {
		var contents []string
		for _, tw := range post.Tweets {
			contents = append(contents, tw.Content)
		}
		postBody = strings.Join(contents, "\n\n")
	}

	// Bilder: Post.Images (lokale Dateien oder https-URLs); bei Threads-artigen Posts das erste Tweet-Bild
	images := post.Images
	if len(images) == 0 {
		for _, tw := range post.Tweets {
			if tw.Image != "" {
				images = []string{tw.Image}
				break
			}
		}
	}

	// Videos haben einen eigenen Endpunkt und stehen immer allein in einem Beitrag.
	for _, img := range images {
		if !isVideo(img) {
			continue
		}
		if len(images) > 1 {
			return "", fmt.Errorf("facebook: a video must be the only attachment of a post (got %d)", len(images))
		}
		return f.uploadVideo(ctx, token, img, postBody)
	}

	// Ein Bild: Foto-Post mit Bildunterschrift.
	if len(images) == 1 {
		id, postID, err := f.uploadPhoto(ctx, token, images[0], postBody, post.AltAt(0), true)
		if err != nil {
			return "", err
		}
		if postID != "" {
			return postID, nil
		}
		return id, nil
	}

	// Mehrere Bilder: unveröffentlichte Fotos hochladen und an einen Feed-Post hängen.
	var attached []string
	for n, img := range images {
		id, _, err := f.uploadPhoto(ctx, token, img, "", post.AltAt(n), false)
		if err != nil {
			return "", err
		}
		b, _ := json.Marshal(map[string]string{"media_fbid": id})
		attached = append(attached, string(b))
	}

	// Standard-Textpost
	feedURL := fmt.Sprintf(f.baseURL+"/%s/feed", f.pageID)
	data := url.Values{}
	data.Set("message", postBody)
	data.Set("access_token", token)
	for n, a := range attached {
		data.Set(fmt.Sprintf("attached_media[%d]", n), a)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", feedURL, strings.NewReader(data.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := f.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		respBody, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("facebook feed post failed (status %d): %s", resp.StatusCode, string(respBody))
	}

	var feedResp struct {
		ID string `json:"id"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&feedResp); err != nil {
		return "", err
	}

	return feedResp.ID, nil
}

// FetchAnalytics holt Likes, Shares und Comments für den Post
func (f *FacebookPlatform) FetchAnalytics(ctx context.Context, platformID string) (models.AnalyticsData, error) {
	token, err := f.getPageToken(ctx)
	if err != nil {
		return models.AnalyticsData{}, err
	}

	analyticsURL := fmt.Sprintf(
		f.baseURL+"/%s?fields=likes.summary(true),comments.summary(true),shares&access_token=%s",
		platformID,
		token,
	)

	resp, err := f.client.Get(analyticsURL)
	if err != nil {
		return models.AnalyticsData{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return models.AnalyticsData{}, fmt.Errorf("facebook graph analytics returned status %d", resp.StatusCode)
	}

	var graphResp struct {
		Likes struct {
			Summary struct {
				TotalCount int `json:"total_count"`
			} `json:"summary"`
		} `json:"likes"`
		Comments struct {
			Summary struct {
				TotalCount int `json:"total_count"`
			} `json:"summary"`
		} `json:"comments"`
		Shares struct {
			Count int `json:"count"`
		} `json:"shares"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&graphResp); err != nil {
		return models.AnalyticsData{}, err
	}

	likes := graphResp.Likes.Summary.TotalCount
	comments := graphResp.Comments.Summary.TotalCount
	shares := graphResp.Shares.Count

	return models.AnalyticsData{
		PlatformID:  platformID,
		Likes:       likes,
		Shares:      shares,
		Comments:    comments,
		Impressions: likes*15 + shares*60 + comments*25 + 50,
		FetchedAt:   time.Now(),
	}, nil
}

// Delete removes a Page post via the Graph API (DELETE /{post-id}).
func (f *FacebookPlatform) Delete(ctx context.Context, platformID string) error {
	token, err := f.getPageToken(ctx)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, f.baseURL+"/"+url.PathEscape(platformID)+"?access_token="+url.QueryEscape(token), nil)
	if err != nil {
		return err
	}
	return doDelete(f.client, req, "facebook")
}

// useStaticPageToken accepts a Page access token or a user token that manages the page
// (the page's own token is then read from the page node, or from /me/accounts), resolves the
// numeric page id (page_id may be the vanity name), verifies the final token really acts as
// the page and stores it.
func (f *FacebookPlatform) useStaticPageToken(ctx context.Context, token string) error {
	get := func(path, tok string) (int, []byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, f.baseURL+path+"&access_token="+url.QueryEscape(tok), nil)
		if err != nil {
			return 0, nil, err
		}
		resp, err := f.client.Do(req)
		if err != nil {
			return 0, nil, err
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, b, nil
	}

	// 0. A short-lived user token (about an hour) is exchanged for a long-lived one first: page
	//    tokens derived from a long-lived user token do not expire. Page tokens simply fail here.
	if f.appID != "" && f.appSecret != "" {
		q := "/oauth/access_token?grant_type=fb_exchange_token&client_id=" + url.QueryEscape(f.appID) + "&client_secret=" + url.QueryEscape(f.appSecret) + "&fb_exchange_token=" + url.QueryEscape(token)
		if req, err := http.NewRequestWithContext(ctx, http.MethodGet, f.baseURL+q, nil); err == nil {
			if resp, err := f.client.Do(req); err == nil {
				var ll struct {
					AccessToken string `json:"access_token"`
				}
				if resp.StatusCode == http.StatusOK && json.NewDecoder(resp.Body).Decode(&ll) == nil && ll.AccessToken != "" {
					token = ll.AccessToken
				}
				resp.Body.Close()
			}
		}
	}

	// 1. The page node: a user token with a role on the page gets the page token in access_token;
	//    a page token gets no such field. Works also when /me/accounts is empty (business-owned pages).
	pageID := f.pageID
	derived := false
	if code, b, err := get("/"+url.PathEscape(f.pageID)+"?fields=id,name,access_token", token); err == nil && code == http.StatusOK {
		var n struct {
			ID          string `json:"id"`
			AccessToken string `json:"access_token"`
		}
		if json.Unmarshal(b, &n) == nil && n.ID != "" {
			pageID = n.ID
			if n.AccessToken != "" {
				token, derived = n.AccessToken, true
			}
		}
	}
	// 2. Fallback: pages listed by /me/accounts.
	if !derived {
		if code, b, err := get("/me/accounts?fields=id,name,access_token", token); err == nil && code == http.StatusOK {
			var accs struct {
				Data []struct {
					ID          string `json:"id"`
					Name        string `json:"name"`
					AccessToken string `json:"access_token"`
				} `json:"data"`
			}
			if json.Unmarshal(b, &accs) == nil {
				for _, a := range accs.Data {
					if (a.ID == pageID || strings.EqualFold(a.Name, pageID)) && a.AccessToken != "" {
						token, pageID = a.AccessToken, a.ID
						break
					}
				}
			}
		}
	}

	// 3. A Page token's /me is the page itself.
	code, b, err := get("/me?fields=id,name", token)
	if err != nil {
		return err
	}
	var me struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if code != http.StatusOK || json.Unmarshal(b, &me) != nil || me.ID == "" {
		return fmt.Errorf("facebook token rejected (status %d): %s", code, b)
	}
	if me.ID != pageID {
		return fmt.Errorf("facebook: this is a user token (it identifies %q) and no page token for %q could be derived from it — make sure you are admin of the page and picked it in the permission dialog, or use the Page token (Graph Explorer: \"User or Page\" → pick the page)", me.Name, f.pageID)
	}
	if me.ID != f.pageID {
		f.pageID = me.ID
		config.ActiveConfig.Facebook.PageID = me.ID
		_ = config.SaveConfig()
	}
	if err := f.store.SaveToken(ctx, models.PlatformFacebook, token, "", nil); err != nil {
		return fmt.Errorf("save page token: %w", err)
	}
	// the pasted token was only the input: do not keep a user token in the plaintext config
	config.ActiveConfig.Facebook.PageToken = ""
	_ = config.SaveConfig()
	fmt.Printf("✓ Facebook-Seite %q (ID %s) verbunden.\n", me.Name, me.ID)
	return nil
}

// uploadPhoto puts one photo on the page: a local file is sent as multipart, an https:// URL is
// handed to Facebook to fetch. published=false creates an unpublished photo to attach to a post.
// alt is optional; if Facebook rejects the request with it, it is retried without.
func (f *FacebookPlatform) uploadPhoto(ctx context.Context, token, src, caption, alt string, published bool) (id, postID string, err error) {
	send := func(alt string) (int, []byte, error) {
		var body io.Reader
		var ctype string
		fields := map[string]string{"access_token": token, "published": fmt.Sprintf("%t", published)}
		if caption != "" {
			fields["caption"] = caption
		}
		if alt != "" {
			fields["alt_text_custom"] = alt
		}
		if strings.HasPrefix(src, "https://") {
			form := url.Values{"url": {src}}
			for k, v := range fields {
				form.Set(k, v)
			}
			body, ctype = strings.NewReader(form.Encode()), "application/x-www-form-urlencoded"
		} else {
			file, err := os.Open(src)
			if err != nil {
				return 0, nil, fmt.Errorf("open image file: %w", err)
			}
			defer file.Close()
			buf := &bytes.Buffer{}
			w := multipart.NewWriter(buf)
			part, err := w.CreateFormFile("source", filepath.Base(src))
			if err != nil {
				return 0, nil, err
			}
			if _, err := io.Copy(part, file); err != nil {
				return 0, nil, err
			}
			for k, v := range fields {
				_ = w.WriteField(k, v)
			}
			w.Close()
			body, ctype = buf, w.FormDataContentType()
		}
		req, err := http.NewRequestWithContext(ctx, "POST", fmt.Sprintf(f.baseURL+"/%s/photos", f.pageID), body)
		if err != nil {
			return 0, nil, err
		}
		req.Header.Set("Content-Type", ctype)
		resp, err := f.client.Do(req)
		if err != nil {
			return 0, nil, err
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, b, nil
	}

	code, b, err := send(alt)
	if err == nil && code != http.StatusOK && code != http.StatusCreated && alt != "" {
		code, b, err = send("") // alt text is nice-to-have: never let it block a post
	}
	if err != nil {
		return "", "", err
	}
	if code != http.StatusOK && code != http.StatusCreated {
		return "", "", fmt.Errorf("facebook photo post failed (status %d): %s", code, b)
	}
	var r struct {
		PostID string `json:"post_id"`
		ID     string `json:"id"`
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return "", "", err
	}
	return r.ID, r.PostID, nil
}

// uploadVideo publishes one video on the page: a local file is streamed as multipart, an https://
// URL is handed to Facebook to fetch.
func (f *FacebookPlatform) uploadVideo(ctx context.Context, token, src, description string) (string, error) {
	fields := url.Values{"access_token": {token}, "description": {description}}
	var body io.Reader
	var ctype string
	if strings.HasPrefix(src, "https://") {
		fields.Set("file_url", src)
		body, ctype = strings.NewReader(fields.Encode()), "application/x-www-form-urlencoded"
	} else {
		file, err := os.Open(src)
		if err != nil {
			return "", fmt.Errorf("open video file: %w", err)
		}
		defer file.Close()
		pr, pw := io.Pipe()
		w := multipart.NewWriter(pw)
		go func() {
			var err error
			for k := range fields {
				if err == nil {
					err = w.WriteField(k, fields.Get(k))
				}
			}
			var part io.Writer
			if err == nil {
				part, err = w.CreateFormFile("source", filepath.Base(src))
			}
			if err == nil {
				_, err = io.Copy(part, file)
			}
			if err == nil {
				err = w.Close()
			}
			pw.CloseWithError(err)
		}()
		defer pr.Close()
		body, ctype = pr, w.FormDataContentType()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, fmt.Sprintf(f.baseURL+"/%s/videos", f.pageID), body)
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", ctype)
	slow := *f.client
	slow.Timeout = 10 * time.Minute // uploads take longer than the 20 s of the other calls
	resp, err := slow.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		return "", fmt.Errorf("facebook video post failed (status %d): %s", resp.StatusCode, b)
	}
	var r struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(b, &r); err != nil || r.ID == "" {
		return "", fmt.Errorf("facebook video post: no id in answer: %s", b)
	}
	return r.ID, nil
}
