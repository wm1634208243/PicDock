package app

import (
	"context"
	"os"
	"path/filepath"
	"time"

	"github.com/wm1634208243/PicDock/internal/storage"
)

const (
	imageCacheLimit = 4096
	imageCacheTTL   = 5 * time.Minute
)

func (s *Server) cachedImage(id string) (cachedImage, bool) {
	s.imageCacheMu.Lock()
	defer s.imageCacheMu.Unlock()
	element, ok := s.imageCache[id]
	if !ok {
		return cachedImage{}, false
	}
	entry := element.Value.(imageCacheEntry).value
	if time.Now().After(entry.expires) {
		delete(s.imageCache, id)
		s.imageCacheOrder.Remove(element)
		return cachedImage{}, false
	}
	s.imageCacheOrder.MoveToFront(element)
	return entry, true
}

func (s *Server) cacheImage(id string, entry cachedImage) {
	s.imageCacheMu.Lock()
	defer s.imageCacheMu.Unlock()
	if existing, ok := s.imageCache[id]; ok {
		existing.Value = imageCacheEntry{id: id, value: entry}
		s.imageCacheOrder.MoveToFront(existing)
		return
	}
	if s.imageCacheOrder.Len() == imageCacheLimit {
		oldest := s.imageCacheOrder.Back()
		delete(s.imageCache, oldest.Value.(imageCacheEntry).id)
		s.imageCacheOrder.Remove(oldest)
	}
	s.imageCache[id] = s.imageCacheOrder.PushFront(imageCacheEntry{id: id, value: entry})
}

func (s *Server) forgetImage(id string) {
	s.imageCacheMu.Lock()
	defer s.imageCacheMu.Unlock()
	if element, ok := s.imageCache[id]; ok {
		delete(s.imageCache, id)
		s.imageCacheOrder.Remove(element)
	}
}

type imageCacheEntry struct {
	id    string
	value cachedImage
}

func (s *Server) storageAndBackend(ctx context.Context, id string) (storageRecord, *storage.Backend, error) {
	s.storageCacheMu.RLock()
	cached, ok := s.storageCache[id]
	s.storageCacheMu.RUnlock()
	if ok {
		return cached.record, cached.backend, nil
	}
	record, err := s.storage(ctx, id)
	if err != nil {
		return record, nil, err
	}
	backend, err := s.backend(record)
	if err != nil {
		return record, nil, err
	}
	s.storageCacheMu.Lock()
	if cached, ok = s.storageCache[id]; ok {
		record, backend = cached.record, cached.backend
	} else {
		s.storageCache[id] = cachedStorage{record: record, backend: backend}
	}
	s.storageCacheMu.Unlock()
	return record, backend, nil
}

func (s *Server) forgetStorage(id string) {
	s.storageCacheMu.Lock()
	delete(s.storageCache, id)
	s.storageCacheMu.Unlock()
}

func (s *Server) thumbnailPath(id string) string {
	return filepath.Join(s.cfg.UploadDir, ".thumbnails", id+".jpg")
}

func (s *Server) trashThumbnailPath(id string) string {
	return filepath.Join(s.cfg.UploadDir, ".thumbnails", "trash-"+id+".jpg")
}

func (s *Server) liveCachePath(id, ext string) string {
	if ext == "" {
		ext = ".mov"
	}
	if ext[0] != '.' {
		ext = "." + ext
	}
	return filepath.Join(s.cfg.UploadDir, ".thumbnails", "live-"+id+ext)
}

func (s *Server) removeLiveCache(id string) {
	for _, ext := range []string{".mov", ".mp4", ".m4v", ".qt"} {
		_ = os.Remove(s.liveCachePath(id, ext))
	}
}

func (s *Server) invalidateSettingsCache() {
	s.settingsCacheMu.Lock()
	s.settingsLoaded = false
	s.settingsCacheMu.Unlock()
}

func (s *Server) loadImage(ctx context.Context, id string) (cachedImage, error) {
	var entry cachedImage
	err := s.db.QueryRow(ctx, "SELECT storage_id,object_key,mime,extension,size,width,height,sha256,live_video_key,live_video_mime,live_video_size,created_at FROM images WHERE id=$1 AND state='ready' AND deleted_at IS NULL", id).Scan(&entry.storageID, &entry.key, &entry.mime, &entry.extension, &entry.size, &entry.width, &entry.height, &entry.sha256, &entry.liveVideoKey, &entry.liveVideoMime, &entry.liveVideoSize, &entry.created)
	if err == nil {
		entry.expires = time.Now().Add(imageCacheTTL)
	}
	return entry, err
}
