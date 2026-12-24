package app

import (
	"context"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	maxBufferedImageViews = 10000
	maxBufferedReferers   = 500
)

type statsBuffer struct {
	imageViews     map[string]int64
	dailyViews     int64
	dailyLiveViews int64
	dailyBlocked   int64
	refererHits    map[string]int64
	refererBlocked map[string]int64
}

func (b *statsBuffer) empty() bool {
	return b.dailyViews == 0 && b.dailyLiveViews == 0 && b.dailyBlocked == 0 &&
		len(b.imageViews) == 0 && len(b.refererHits) == 0 && len(b.refererBlocked) == 0
}

func extractRefererHost(r *http.Request) string {
	raw := strings.TrimSpace(r.Header.Get("Referer"))
	if raw == "" {
		return "(direct)"
	}
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" {
		return "(other)"
	}
	host := strings.ToLower(u.Hostname())
	if len(host) > 120 {
		host = host[:120]
	}
	return host
}

func (s *Server) isAdminConsoleReferer(r *http.Request) bool {
	raw := strings.TrimSpace(r.Header.Get("Referer"))
	if raw == "" {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" {
		return false
	}
	if !strings.HasPrefix(u.Path, "/admin") {
		return false
	}
	pub, err := url.Parse(s.cfg.PublicURL)
	if err != nil || pub.Hostname() == "" {
		return false
	}
	return strings.EqualFold(u.Hostname(), pub.Hostname())
}

func (s *Server) recordImageView(id string, r *http.Request, isLive bool) {
	if r.Method == http.MethodHead || s.isAdminConsoleReferer(r) {
		return
	}
	host := extractRefererHost(r)
	s.statsMu.Lock()
	defer s.statsMu.Unlock()
	if isLive {
		s.stats.dailyLiveViews++
	} else {
		s.stats.dailyViews++
		if s.stats.imageViews == nil {
			s.stats.imageViews = make(map[string]int64, 64)
		}
		if _, exists := s.stats.imageViews[id]; exists || len(s.stats.imageViews) < maxBufferedImageViews {
			s.stats.imageViews[id]++
		}
	}
	if s.stats.refererHits == nil {
		s.stats.refererHits = make(map[string]int64, 32)
	}
	if _, exists := s.stats.refererHits[host]; exists || len(s.stats.refererHits) < maxBufferedReferers {
		s.stats.refererHits[host]++
	}
}

func (s *Server) recordHotlinkBlocked(r *http.Request) {
	host := extractRefererHost(r)
	s.statsMu.Lock()
	defer s.statsMu.Unlock()
	s.stats.dailyBlocked++
	if s.stats.refererBlocked == nil {
		s.stats.refererBlocked = make(map[string]int64, 16)
	}
	if _, exists := s.stats.refererBlocked[host]; exists || len(s.stats.refererBlocked) < maxBufferedReferers {
		s.stats.refererBlocked[host]++
	}
}

func (s *Server) takeStatsSnapshot() statsBuffer {
	s.statsMu.Lock()
	defer s.statsMu.Unlock()
	snap := s.stats
	s.stats = statsBuffer{}
	return snap
}

func (s *Server) flushStats(ctx context.Context) {
	if s.db == nil {
		return
	}
	snap := s.takeStatsSnapshot()
	if snap.empty() {
		return
	}
	flushCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	tx, err := s.db.Begin(flushCtx)
	if err != nil {
		slog.Warn("stats flush begin failed", "error", err)
		return
	}
	defer tx.Rollback(flushCtx)

	if snap.dailyViews > 0 || snap.dailyLiveViews > 0 || snap.dailyBlocked > 0 {
		if _, err := tx.Exec(flushCtx, `
INSERT INTO daily_stats(day, views, live_views, hotlink_blocked)
VALUES ((NOW() AT TIME ZONE 'UTC')::date, $1, $2, $3)
ON CONFLICT (day) DO UPDATE SET
  views = daily_stats.views + EXCLUDED.views,
  live_views = daily_stats.live_views + EXCLUDED.live_views,
  hotlink_blocked = daily_stats.hotlink_blocked + EXCLUDED.hotlink_blocked`,
			snap.dailyViews, snap.dailyLiveViews, snap.dailyBlocked); err != nil {
			slog.Warn("stats flush daily_stats failed", "error", err)
			return
		}
	}

	if len(snap.imageViews) > 0 {
		ids := make([]string, 0, len(snap.imageViews))
		deltas := make([]int64, 0, len(snap.imageViews))
		for id, delta := range snap.imageViews {
			ids = append(ids, id)
			deltas = append(deltas, delta)
		}
		if _, err := tx.Exec(flushCtx, `
UPDATE images SET views = images.views + v.delta
FROM (SELECT unnest($1::uuid[]) AS id, unnest($2::bigint[]) AS delta) v
WHERE images.id = v.id`, ids, deltas); err != nil {
			slog.Warn("stats flush image views failed", "error", err)
			return
		}
	}

	if len(snap.refererHits) > 0 || len(snap.refererBlocked) > 0 {
		hostSet := make(map[string]struct{}, len(snap.refererHits)+len(snap.refererBlocked))
		for h := range snap.refererHits {
			hostSet[h] = struct{}{}
		}
		for h := range snap.refererBlocked {
			hostSet[h] = struct{}{}
		}
		hosts := make([]string, 0, len(hostSet))
		hits := make([]int64, 0, len(hostSet))
		blocked := make([]int64, 0, len(hostSet))
		for h := range hostSet {
			hosts = append(hosts, h)
			hits = append(hits, snap.refererHits[h])
			blocked = append(blocked, snap.refererBlocked[h])
		}
		if _, err := tx.Exec(flushCtx, `
INSERT INTO daily_referers(day, host, hits, blocked)
SELECT (NOW() AT TIME ZONE 'UTC')::date, t.host, t.hits, t.blocked
FROM unnest($1::text[], $2::bigint[], $3::bigint[]) AS t(host, hits, blocked)
ON CONFLICT (day, host) DO UPDATE SET
  hits = daily_referers.hits + EXCLUDED.hits,
  blocked = daily_referers.blocked + EXCLUDED.blocked`, hosts, hits, blocked); err != nil {
			slog.Warn("stats flush referers failed", "error", err)
			return
		}
	}

	if err := tx.Commit(flushCtx); err != nil {
		slog.Warn("stats flush commit failed", "error", err)
	}
}

func (s *Server) pruneOldStats(ctx context.Context) {
	_, _ = s.db.Exec(ctx, "DELETE FROM daily_stats WHERE day < (NOW() AT TIME ZONE 'UTC')::date - INTERVAL '90 days'")
	_, _ = s.db.Exec(ctx, "DELETE FROM daily_referers WHERE day < (NOW() AT TIME ZONE 'UTC')::date - INTERVAL '90 days'")
}

func (s *Server) statsOverview(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Days int `json:"days"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	days := req.Days
	if days <= 0 {
		days = 30
	}
	if days < 7 {
		days = 7
	}
	if days > 90 {
		days = 90
	}

	// Flush pending in-memory counters so the admin sees real-time numbers.
	s.flushStats(r.Context())

	ctx := r.Context()
	var summary struct {
		TotalImages     int64 `json:"total_images"`
		TotalBytes      int64 `json:"total_bytes"`
		LivePhotos      int64 `json:"live_photos"`
		LiveBytes       int64 `json:"live_bytes"`
		TrashImages     int64 `json:"trash_images"`
		TrashBytes      int64 `json:"trash_bytes"`
		TotalViews      int64 `json:"total_views"`
		TodayViews      int64 `json:"today_views"`
		PeriodViews     int64 `json:"period_views"`
		PeriodLiveViews int64 `json:"period_live_views"`
		PeriodBlocked   int64 `json:"period_blocked"`
	}
	ownerArgs := []any{}
	ownerWhere := ""
	if !s.seesAllImages(r) {
		ownerArgs = append(ownerArgs, s.sessionUsername(r))
		ownerWhere = " WHERE uploaded_by=$1"
	}
	if err := s.db.QueryRow(ctx, `
SELECT
  COUNT(*) FILTER (WHERE state='ready' AND deleted_at IS NULL),
  COALESCE(SUM(size) FILTER (WHERE state='ready' AND deleted_at IS NULL), 0),
  COUNT(*) FILTER (WHERE state='ready' AND deleted_at IS NULL AND live_video_key <> ''),
  COALESCE(SUM(live_video_size) FILTER (WHERE state='ready' AND deleted_at IS NULL AND live_video_key <> ''), 0),
  COUNT(*) FILTER (WHERE state='ready' AND deleted_at IS NOT NULL),
  COALESCE(SUM(size) FILTER (WHERE state='ready' AND deleted_at IS NOT NULL), 0),
  COALESCE(SUM(views) FILTER (WHERE state='ready' AND deleted_at IS NULL), 0)
FROM images`+ownerWhere, ownerArgs...).Scan(
		&summary.TotalImages, &summary.TotalBytes, &summary.LivePhotos, &summary.LiveBytes,
		&summary.TrashImages, &summary.TrashBytes, &summary.TotalViews,
	); err != nil {
		return err
	}

	if s.seesAllImages(r) {
		_ = s.db.QueryRow(ctx, `
SELECT COALESCE(views, 0) FROM daily_stats WHERE day = (NOW() AT TIME ZONE 'UTC')::date`).Scan(&summary.TodayViews)

		if err := s.db.QueryRow(ctx, `
SELECT COALESCE(SUM(views), 0), COALESCE(SUM(live_views), 0), COALESCE(SUM(hotlink_blocked), 0)
FROM daily_stats
WHERE day >= (NOW() AT TIME ZONE 'UTC')::date - make_interval(days => $1 - 1)`, days).Scan(
			&summary.PeriodViews, &summary.PeriodLiveViews, &summary.PeriodBlocked,
		); err != nil {
			return err
		}
	} else {
		summary.PeriodViews = summary.TotalViews
		summary.TodayViews = summary.TotalViews
	}

	// Build zero-filled date spine for the last N days.
	type uploadDay struct {
		Day   string `json:"day"`
		Count int64  `json:"count"`
		Bytes int64  `json:"bytes"`
	}
	type viewDay struct {
		Day       string `json:"day"`
		Views     int64  `json:"views"`
		LiveViews int64  `json:"live_views"`
		Blocked   int64  `json:"blocked"`
	}

	nowUTC := time.Now().UTC()
	startDay := time.Date(nowUTC.Year(), nowUTC.Month(), nowUTC.Day(), 0, 0, 0, 0, time.UTC).AddDate(0, 0, -(days - 1))
	uploadByDay := make(map[string]uploadDay, days)
	viewByDay := make(map[string]viewDay, days)

	uploadArgs := []any{days}
	uploadOwner := ""
	if !s.seesAllImages(r) {
		uploadArgs = append(uploadArgs, s.sessionUsername(r))
		uploadOwner = " AND uploaded_by=$2"
	}
	uRows, err := s.db.Query(ctx, `
SELECT to_char((created_at AT TIME ZONE 'UTC')::date, 'YYYY-MM-DD') AS d,
       COUNT(*), COALESCE(SUM(size + live_video_size), 0)
FROM images
WHERE state='ready' AND created_at >= (((NOW() AT TIME ZONE 'UTC')::date - make_interval(days => $1 - 1)) AT TIME ZONE 'UTC')`+uploadOwner+`
GROUP BY 1 ORDER BY 1`, uploadArgs...)
	if err != nil {
		return err
	}
	for uRows.Next() {
		var it uploadDay
		if err := uRows.Scan(&it.Day, &it.Count, &it.Bytes); err != nil {
			uRows.Close()
			return err
		}
		uploadByDay[it.Day] = it
	}
	uRows.Close()

	if s.seesAllImages(r) {
		vRows, err := s.db.Query(ctx, `
SELECT to_char(day, 'YYYY-MM-DD') AS d, views, live_views, hotlink_blocked
FROM daily_stats
WHERE day >= (NOW() AT TIME ZONE 'UTC')::date - make_interval(days => $1 - 1)
ORDER BY day`, days)
		if err != nil {
			return err
		}
		for vRows.Next() {
			var it viewDay
			if err := vRows.Scan(&it.Day, &it.Views, &it.LiveViews, &it.Blocked); err != nil {
				vRows.Close()
				return err
			}
			viewByDay[it.Day] = it
		}
		vRows.Close()
	}

	uploadTrend := make([]uploadDay, 0, days)
	viewTrend := make([]viewDay, 0, days)
	for i := 0; i < days; i++ {
		d := startDay.AddDate(0, 0, i).Format("2006-01-02")
		if u, ok := uploadByDay[d]; ok {
			uploadTrend = append(uploadTrend, u)
		} else {
			uploadTrend = append(uploadTrend, uploadDay{Day: d})
		}
		if v, ok := viewByDay[d]; ok {
			viewTrend = append(viewTrend, v)
		} else {
			viewTrend = append(viewTrend, viewDay{Day: d})
		}
	}

	// Format distribution
	type formatStat struct {
		Format string `json:"format"`
		Count  int64  `json:"count"`
		Bytes  int64  `json:"bytes"`
	}
	formats := []formatStat{}
	formatOwner := ""
	if ownerWhere != "" {
		formatOwner = " AND uploaded_by=$1"
	}
	fRows, err := s.db.Query(ctx, `
SELECT UPPER(extension), COUNT(*), COALESCE(SUM(size), 0)
FROM images
WHERE state='ready' AND deleted_at IS NULL`+formatOwner+`
GROUP BY UPPER(extension)
ORDER BY COUNT(*) DESC`, ownerArgs...)
	if err != nil {
		return err
	}
	for fRows.Next() {
		var f formatStat
		if err := fRows.Scan(&f.Format, &f.Count, &f.Bytes); err != nil {
			fRows.Close()
			return err
		}
		formats = append(formats, f)
	}
	fRows.Close()

	// Storage distribution
	type storageStat struct {
		ID    string `json:"id"`
		Name  string `json:"name"`
		Kind  string `json:"kind"`
		Count int64  `json:"count"`
		Bytes int64  `json:"bytes"`
	}
	storages := []storageStat{}
	storageJoin := ""
	if ownerWhere != "" {
		storageJoin = " AND i.uploaded_by=$1"
	}
	sRows, err := s.db.Query(ctx, `
SELECT s.id, s.name, s.kind,
       COUNT(i.id) FILTER (WHERE i.state='ready' AND i.deleted_at IS NULL),
       COALESCE(SUM(i.size + i.live_video_size) FILTER (WHERE i.state='ready' AND i.deleted_at IS NULL), 0)
FROM storages s
LEFT JOIN images i ON i.storage_id = s.id`+storageJoin+`
GROUP BY s.id
ORDER BY 5 DESC, s.created_at ASC`, ownerArgs...)
	if err != nil {
		return err
	}
	for sRows.Next() {
		var st storageStat
		if err := sRows.Scan(&st.ID, &st.Name, &st.Kind, &st.Count, &st.Bytes); err != nil {
			sRows.Close()
			return err
		}
		storages = append(storages, st)
	}
	sRows.Close()

	// Top viewed images
	type topImage struct {
		ID           string `json:"id"`
		Filename     string `json:"filename"`
		Extension    string `json:"extension"`
		URL          string `json:"url"`
		ThumbnailURL string `json:"thumbnail_url"`
		Size         int64  `json:"size"`
		Width        int    `json:"width"`
		Height       int    `json:"height"`
		Views        int64  `json:"views"`
		IsLive       bool   `json:"is_live,omitempty"`
		StorageName  string `json:"storage_name"`
	}
	topViewed := []topImage{}
	topOwner := ""
	if ownerWhere != "" {
		topOwner = " AND i.uploaded_by=$1"
	}
	tvRows, err := s.db.Query(ctx, `
SELECT i.id, i.filename, i.extension, i.size, i.width, i.height, i.views, (i.live_video_key <> ''), s.name
FROM images i
JOIN storages s ON s.id = i.storage_id
WHERE i.state='ready' AND i.deleted_at IS NULL AND i.views > 0`+topOwner+`
ORDER BY i.views DESC, i.created_at DESC
LIMIT 10`, ownerArgs...)
	if err != nil {
		return err
	}
	for tvRows.Next() {
		var it topImage
		if err := tvRows.Scan(&it.ID, &it.Filename, &it.Extension, &it.Size, &it.Width, &it.Height, &it.Views, &it.IsLive, &it.StorageName); err != nil {
			tvRows.Close()
			return err
		}
		it.URL = s.imageURL(it.ID, it.Extension)
		it.ThumbnailURL = "/t/" + it.ID + "." + it.Extension
		topViewed = append(topViewed, it)
	}
	tvRows.Close()

	// Top largest images
	topLargest := []topImage{}
	tlRows, err := s.db.Query(ctx, `
SELECT i.id, i.filename, i.extension, (i.size + i.live_video_size), i.width, i.height, i.views, (i.live_video_key <> ''), s.name
FROM images i
JOIN storages s ON s.id = i.storage_id
WHERE i.state='ready' AND i.deleted_at IS NULL`+topOwner+`
ORDER BY (i.size + i.live_video_size) DESC, i.created_at DESC
LIMIT 10`, ownerArgs...)
	if err != nil {
		return err
	}
	for tlRows.Next() {
		var it topImage
		if err := tlRows.Scan(&it.ID, &it.Filename, &it.Extension, &it.Size, &it.Width, &it.Height, &it.Views, &it.IsLive, &it.StorageName); err != nil {
			tlRows.Close()
			return err
		}
		it.URL = s.imageURL(it.ID, it.Extension)
		it.ThumbnailURL = "/t/" + it.ID + "." + it.Extension
		topLargest = append(topLargest, it)
	}
	tlRows.Close()

	// Top referer hosts
	type refererStat struct {
		Host    string `json:"host"`
		Hits    int64  `json:"hits"`
		Blocked int64  `json:"blocked"`
	}
	topReferers := []refererStat{}
	if s.seesAllImages(r) {
		rRows, err := s.db.Query(ctx, `
SELECT host, COALESCE(SUM(hits), 0), COALESCE(SUM(blocked), 0)
FROM daily_referers
WHERE day >= (NOW() AT TIME ZONE 'UTC')::date - make_interval(days => $1 - 1)
GROUP BY host
ORDER BY (COALESCE(SUM(hits), 0) + COALESCE(SUM(blocked), 0)) DESC
LIMIT 10`, days)
		if err != nil {
			return err
		}
		for rRows.Next() {
			var rf refererStat
			if err := rRows.Scan(&rf.Host, &rf.Hits, &rf.Blocked); err != nil {
				rRows.Close()
				return err
			}
			topReferers = append(topReferers, rf)
		}
		rRows.Close()
	}

	return respond(w, 200, map[string]any{
		"days":         days,
		"summary":      summary,
		"upload_trend": uploadTrend,
		"view_trend":   viewTrend,
		"formats":      formats,
		"storages":     storages,
		"top_viewed":   topViewed,
		"top_largest":  topLargest,
		"top_referers": topReferers,
	})
}
