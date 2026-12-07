package lab

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

// Only battle-record imports can register public artwork for the local cache.
func officialArtURL(u *url.URL) bool {
	if u.Scheme != "https" || u.Port() != "" || u.User != nil {
		return false
	}
	switch u.Hostname() {
	case "act-webstatic.mihoyo.com", "act-webstatic.hoyoverse.com", "act-webstatic.miyoushe.com",
		"upload-bbs.miyoushe.com", "upload-bbs.mihoyo.com", "upload-os-bbs.hoyolab.com",
		"act-upload.mihoyo.com", "act-upload.hoyoverse.com", "webstatic.mihoyo.com":
		return true
	}
	return false
}

func registerArt(ctx context.Context, tx *sql.Tx, field *string) error {
	u, err := url.Parse(*field)
	if err != nil || !officialArtURL(u) {
		*field = ""
		return nil
	}
	hash := sha256.Sum256([]byte(*field))
	id := hex.EncodeToString(hash[:])
	_, err = tx.ExecContext(ctx, "INSERT OR IGNORE INTO lab_art(id,url) VALUES(?,?)", id, *field)
	*field = "/api/art/" + id
	return err
}

var artClient = http.Client{Timeout: 14 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
	if len(via) > 3 || !officialArtURL(req.URL) {
		return errors.New("无效的战绩素材地址")
	}
	return nil
}}

func (s *Store) Art(ctx context.Context, id string) ([]byte, error) {
	var address string
	var data []byte
	if err := s.db.QueryRowContext(ctx, "SELECT url,data FROM lab_art WHERE id=?", id).Scan(&address, &data); err != nil || len(data) > 0 {
		return data, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil || !officialArtURL(req.URL) {
		return nil, errors.New("无效的战绩素材地址")
	}
	resp, err := artClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("战绩素材返回 %d", resp.StatusCode)
	}
	const limit = 8 << 20
	data, err = io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	switch http.DetectContentType(data) {
	case "image/png", "image/jpeg", "image/webp", "image/gif":
	default:
		return nil, errors.New("战绩素材图片无效")
	}
	if len(data) > limit {
		return nil, errors.New("战绩素材过大")
	}
	_, err = s.db.ExecContext(ctx, "UPDATE lab_art SET data=? WHERE id=? AND data IS NULL", data, id)
	return data, err
}
