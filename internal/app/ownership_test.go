package app

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"testing"
)

func pngBytesVariant(t *testing.T, seed uint8) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 20, 10))
	img.Set(0, 0, color.RGBA{R: seed, G: 40, B: 80, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestImageOwnershipIsolation(t *testing.T) {
	s, server := testServer(t)
	client := server.Client()
	adminCookie := loginTest(t, server)

	requestJSON(t, client, server.URL, "users/create", map[string]any{
		"username":    "usera",
		"password":    "usera-password",
		"permissions": []string{"images", "upload"},
	}, adminCookie, 201)
	requestJSON(t, client, server.URL, "users/create", map[string]any{
		"username":    "userb",
		"password":    "userb-password",
		"permissions": []string{"images", "upload"},
	}, adminCookie, 201)

	cookieA := loginAs(t, server, "usera", "usera-password")
	cookieB := loginAs(t, server, "userb", "userb-password")

	uploadedA := uploadTest(t, server, cookieA, "", "", pngBytesVariant(t, 11), 201)["data"].(map[string]any)
	uploadedB := uploadTest(t, server, cookieB, "", "", pngBytesVariant(t, 22), 201)["data"].(map[string]any)
	idA := uploadedA["id"].(string)
	idB := uploadedB["id"].(string)

	var ownerA, ownerB string
	if err := s.db.QueryRow(context.Background(), "SELECT uploaded_by FROM images WHERE id=$1", idA).Scan(&ownerA); err != nil {
		t.Fatal(err)
	}
	if err := s.db.QueryRow(context.Background(), "SELECT uploaded_by FROM images WHERE id=$1", idB).Scan(&ownerB); err != nil {
		t.Fatal(err)
	}
	if ownerA != "usera" || ownerB != "userb" {
		t.Fatalf("owners = %s, %s", ownerA, ownerB)
	}

	listA := requestJSON(t, client, server.URL, "images/list", map[string]any{"page": 1}, cookieA, 200)["data"].(map[string]any)
	if listA["total"].(float64) != 1 {
		t.Fatalf("user A should see only own image: %v", listA)
	}
	itemsA := listA["items"].([]any)
	if itemsA[0].(map[string]any)["id"] != idA {
		t.Fatalf("user A saw unexpected image: %v", itemsA)
	}

	listB := requestJSON(t, client, server.URL, "images/list", map[string]any{"page": 1}, cookieB, 200)["data"].(map[string]any)
	if listB["total"].(float64) != 1 {
		t.Fatalf("user B should see only own image: %v", listB)
	}

	adminList := requestJSON(t, client, server.URL, "images/list", map[string]any{"page": 1}, adminCookie, 200)["data"].(map[string]any)
	if adminList["total"].(float64) != 2 {
		t.Fatalf("admin should see both images: %v", adminList)
	}

	requestJSON(t, client, server.URL, "images/delete", map[string]any{"id": idB}, cookieA, 404)
	requestJSON(t, client, server.URL, "images/update", map[string]any{"id": idB, "alt": "stolen"}, cookieA, 404)
	requestJSON(t, client, server.URL, "images/batch-download", map[string]any{"ids": []string{idB}}, cookieA, 404)

	requestJSON(t, client, server.URL, "images/delete", map[string]any{"id": idB}, cookieB, 200)
	req, _ := http.NewRequest("GET", server.URL+"/api/trash/preview/"+idB+".png", nil)
	req.AddCookie(cookieA)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 404 {
		t.Fatalf("user A fetched user B trash preview: %d", resp.StatusCode)
	}

	requestJSON(t, client, server.URL, "images/delete", map[string]any{"id": idA}, adminCookie, 200)
	adminTrash := requestJSON(t, client, server.URL, "images/list", map[string]any{"page": 1, "trashed": true}, adminCookie, 200)["data"].(map[string]any)
	if adminTrash["total"].(float64) != 2 {
		t.Fatalf("admin should see both trashed images: %v", adminTrash)
	}
}

func TestLegacyImagesBelongToBootstrapAdmin(t *testing.T) {
	s, server := testServer(t)
	adminCookie := loginTest(t, server)
	uploaded := uploadTest(t, server, adminCookie, "", "", pngBytes(t), 201)["data"].(map[string]any)
	id := uploaded["id"].(string)
	if _, err := s.db.Exec(context.Background(), "UPDATE images SET uploaded_by=NULL WHERE id=$1", id); err != nil {
		t.Fatal(err)
	}
	if err := s.assignOrphanUploads(context.Background()); err != nil {
		t.Fatal(err)
	}
	var owner string
	if err := s.db.QueryRow(context.Background(), "SELECT uploaded_by FROM images WHERE id=$1", id).Scan(&owner); err != nil {
		t.Fatal(err)
	}
	if owner != "admin" {
		t.Fatalf("legacy image owner=%s", owner)
	}
}
