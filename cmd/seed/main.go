package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"insta-go/config"
	"insta-go/internal/module/chat"
	"insta-go/internal/module/post"
	"insta-go/internal/module/reel"
	"insta-go/internal/module/story"
	"insta-go/internal/module/user"
	"insta-go/internal/shared/db"
	"insta-go/internal/shared/db/sqlc"
	minioutil "insta-go/internal/shared/minio"
	"insta-go/internal/shared/password"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const seedImagesDir = "/home/alwin/Documents/Projek/Insta-go/web/public/images"

type seedUserSpec struct {
	Username  string
	Email     string
	FullName  string
	Bio       string
	Website   string
	AvatarImg string
	Verified  bool
}

func main() {
	ctx := context.Background()
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	pool, err := db.NewPool(ctx, cfg)
	if err != nil {
		log.Fatalf("connect db: %v", err)
	}
	defer pool.Close()

	minioClient, err := minioutil.NewClient(ctx, cfg)
	if err != nil {
		log.Fatalf("connect minio: %v", err)
	}

	q := sqlc.New(pool)
	txMgr := db.NewTxManager(pool)

	var postCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM posts`).Scan(&postCount); err != nil {
		log.Fatalf("check posts: %v", err)
	}
	if postCount > 0 {
		log.Printf("seed skipped: %d posts already present", postCount)
		return
	}

	pwHash, err := password.Hash("Serambi123!")
	if err != nil {
		log.Fatalf("hash password: %v", err)
	}

	specs := []seedUserSpec{
		{
			Username:  "nadiaputri.id",
			Email:     "nadia@serambi.id",
			FullName:  "Nadia Putri",
			Bio:       "Kurator visual & perajin keramik di Yogyakarta. Menangkap cahaya pagi, kopi, dan cerita lokal.",
			Website:   "https://serambi.id/nadiaputri",
			AvatarImg: "avatar-nadia.jpg",
		},
		{
			Username:  "tarilestari",
			Email:     "tari@serambi.id",
			FullName:  "Tari Lestari",
			Bio:       "Perajin keramik & penyeduh kopi tubruk di Jogja.",
			Website:   "https://taristudio.id",
			AvatarImg: "avatar-tari.jpg",
			Verified:  true,
		},
		{
			Username:  "raka.motret",
			Email:     "raka@serambi.id",
			FullName:  "Raka Pratama",
			Bio:       "Fotografer jalanan & lanskap Nusantara.",
			Website:   "https://rakamotret.id",
			AvatarImg: "avatar-raka.jpg",
		},
		{
			Username:  "citra.dapur",
			Email:     "citra@serambi.id",
			FullName:  "Citra Kirana",
			Bio:       "Berbagi resep rumahan & jajanan pasar klasik.",
			Website:   "https://citradapur.id",
			AvatarImg: "avatar-citra.jpg",
		},
		{
			Username:  "dimas.arsitek",
			Email:     "dimas@serambi.id",
			FullName:  "Dimas Wijaya",
			Bio:       "Arsitektur tropis, kayu jati, dan cahaya alami.",
			Website:   "https://dimasstudio.id",
			AvatarImg: "avatar-dimas.jpg",
		},
	}

	users := make(map[string]uuid.UUID, len(specs))
	for _, sp := range specs {
		uid, err := ensureUser(ctx, q, sp, pwHash)
		if err != nil {
			log.Fatalf("ensure user %s: %v", sp.Username, err)
		}
		users[sp.Username] = uid
		avatarMediaID, err := uploadAndRegisterMedia(ctx, q, minioClient, uid, sqlc.MediaKindAvatar, sp.AvatarImg, 512, 512)
		if err != nil {
			log.Fatalf("upload avatar %s: %v", sp.Username, err)
		}
		if _, err := pool.Exec(ctx,
			`UPDATE users SET bio = $2, website = $3, avatar_media_id = $4, is_verified = $5 WHERE id = $1`,
			uid, sp.Bio, sp.Website, avatarMediaID, sp.Verified,
		); err != nil {
			log.Fatalf("update user profile %s: %v", sp.Username, err)
		}
	}

	// Upload shared feed media under owners.
	mediaFor := func(owner string, kind sqlc.MediaKind, filename string, w, h int32) uuid.UUID {
		id, err := uploadAndRegisterMedia(ctx, q, minioClient, users[owner], kind, filename, w, h)
		if err != nil {
			log.Fatalf("upload media %s: %v", filename, err)
		}
		return id
	}

	userSvc := user.NewService(q, txMgr, minioClient)
	postSvc := post.NewService(q, txMgr, minioClient)
	storySvc := story.NewService(q, txMgr, minioClient)
	reelSvc := reel.NewService(q, txMgr, minioClient)
	chatSvc := chat.NewService(q, txMgr, minioClient, nil, nil)

	// Build social graph around Nadia + all creators.
	for _, target := range []string{"tarilestari", "raka.motret", "citra.dapur", "dimas.arsitek"} {
		_, _ = userSvc.Follow(ctx, users["nadiaputri.id"], target)
	}
	_, _ = userSvc.Follow(ctx, users["tarilestari"], "nadiaputri.id")
	_, _ = userSvc.Follow(ctx, users["raka.motret"], "nadiaputri.id")
	_ = userSvc.ReplaceCloseFriends(ctx, users["nadiaputri.id"], []uuid.UUID{users["tarilestari"], users["raka.motret"]})

	// If developer's account (alwin) exists, also connect it to seeded creators so login works immediately.
	if alwinUser, err := q.GetUserByUsername(ctx, "alwin"); err == nil {
		for _, target := range []string{"nadiaputri.id", "tarilestari", "raka.motret", "citra.dapur", "dimas.arsitek"} {
			_, _ = userSvc.Follow(ctx, alwinUser.ID, target)
		}
		_, _ = userSvc.Follow(ctx, users["tarilestari"], alwinUser.Username)
		_, _ = userSvc.Follow(ctx, users["raka.motret"], alwinUser.Username)
	}

	// Posts (5 realistic Serambi posts including carousel).
	catFotografi := "fotografi"
	catKuliner := "kuliner"
	catKerajinan := "kerajinan"
	catArsitektur := "arsitektur"
	catWisata := "wisata"

	pTari, err := postSvc.Create(ctx, users["tarilestari"], post.CreatePostRequest{
		MediaItems: []post.CreatePostMediaInput{
			{MediaID: mediaFor("tarilestari", sqlc.MediaKindPostImage, "post-kopi-jogja-1.jpg", 1080, 1350), AltText: "Kopi susu gula aren dan klepon di meja kayu"},
			{MediaID: mediaFor("tarilestari", sqlc.MediaKindPostImage, "post-kopi-jogja-2.jpg", 1080, 1350), AltText: "Seduhan kopi tubruk pagi di teras studio"},
		},
		Caption:    "Kopi tubruk pagi dan klepon hangat di teras studio sebelum mulai mengglasir pesanan akhir pekan.",
		Hashtags:   []string{"kopipagi", "yogyakarta", "keramik"},
		Category:   &catKuliner,
		Location:   "Yogyakarta, Indonesia",
		MusicTitle: "Senja di Taman — Efek Rumah Kaca",
		FilterID:   "serambi",
	})
	if err != nil {
		log.Fatalf("create post tari: %v", err)
	}
	topC, err := postSvc.AddComment(ctx, users["tarilestari"], pTari.ID, post.CreateCommentRequest{
		Content: "Yang mau mampir ke studio akhir pekan ini, silakan kabari dulu ya biar disiapkan kopi tubruknya!",
	})
	if err == nil {
		_ = postSvc.PinComment(ctx, users["tarilestari"], topC.ID, true)
	}
	cRaka, err := postSvc.AddComment(ctx, users["raka.motret"], pTari.ID, post.CreateCommentRequest{
		Content: "Cahaya paginya hangat sekali, Tar! Pakai lensa 35mm kah?",
	})
	if err == nil {
		_, _ = postSvc.AddComment(ctx, users["tarilestari"], pTari.ID, post.CreateCommentRequest{
			ParentID: &cRaka.ID,
			Content:  "Betul Rak! 35mm f/2 pas matahari jam 7 pagi.",
		})
	}
	_ = postSvc.SetLike(ctx, users["nadiaputri.id"], pTari.ID, true)
	_ = postSvc.SetLike(ctx, users["raka.motret"], pTari.ID, true)

	pRaka, err := postSvc.Create(ctx, users["raka.motret"], post.CreatePostRequest{
		MediaItems: []post.CreatePostMediaInput{
			{MediaID: mediaFor("raka.motret", sqlc.MediaKindPostImage, "post-uluwatu.jpg", 1080, 1350), AltText: "Tebing Uluwatu saat senja keemasan"},
		},
		Caption:  "Menunggu ombak terakhir mereda di Uluwatu sebelum langit benar-benar gelap.",
		Hashtags: []string{"uluwatu", "bali", "fotografi"},
		Category: &catWisata,
		Location: "Uluwatu, Bali",
	})
	if err == nil {
		_ = postSvc.SetSave(ctx, users["nadiaputri.id"], pRaka.ID, true)
	}

	_, _ = postSvc.Create(ctx, users["nadiaputri.id"], post.CreatePostRequest{
		MediaItems: []post.CreatePostMediaInput{
			{MediaID: mediaFor("nadiaputri.id", sqlc.MediaKindPostImage, "post-keramik.jpg", 1080, 1080), AltText: "Set cangkir dan mangkuk stoneware hijau sage"},
		},
		Caption:  "Gelombang pertama stoneware glasir sage baru keluar dari kiln pagi ini.",
		Hashtags: []string{"keramik", "studio", "kerajinan"},
		Category: &catKerajinan,
		Location: "Yogyakarta, Indonesia",
	})

	_, _ = postSvc.Create(ctx, users["citra.dapur"], post.CreatePostRequest{
		MediaItems: []post.CreatePostMediaInput{
			{MediaID: mediaFor("citra.dapur", sqlc.MediaKindPostImage, "post-bakmi.jpg", 1080, 1350), AltText: "Semangkuk bakmi hangat dengan taburan bawang goreng"},
		},
		Caption:  "Bakmi godog Jawa racikan kuah kaldu kampung untuk hujan sore ini.",
		Hashtags: []string{"kuliner", "bakmi", "masakanrumah"},
		Category: &catKuliner,
		Location: "Solo, Jawa Tengah",
	})

	_, _ = postSvc.Create(ctx, users["dimas.arsitek"], post.CreatePostRequest{
		MediaItems: []post.CreatePostMediaInput{
			{MediaID: mediaFor("dimas.arsitek", sqlc.MediaKindPostImage, "post-arsitektur.jpg", 1080, 1350), AltText: "Fasad tropis dengan kisi-kisi kayu jati"},
		},
		Caption:  "Bermain bayangan lewat kisi-kisi kayu jati agar ruang tamu tetap sejuk tanpa AC di siang terik.",
		Hashtags: []string{"arsitektur", "desaintropis"},
		Category: &catArsitektur,
		Location: "Bandung, Jawa Barat",
	})

	// Reels (3 items across categories).
	_, _ = reelSvc.Create(ctx, users["tarilestari"], reel.CreateReelRequest{
		MediaID:    mediaFor("tarilestari", sqlc.MediaKindReelVideo, "post-tenun.jpg", 1080, 1920),
		Caption:    "Proses menenun benang katun alami di bengkel kecil Yogyakarta.",
		Category:   &catKerajinan,
		AudioTitle: "Suara Asli · Studio Serambi",
	})
	_, _ = reelSvc.Create(ctx, users["raka.motret"], reel.CreateReelRequest{
		MediaID:    mediaFor("raka.motret", sqlc.MediaKindReelVideo, "post-senja-jakarta.jpg", 1080, 1920),
		Caption:    "Siluet senja kota Jakarta dari sudut stasiun lama.",
		Category:   &catFotografi,
		AudioTitle: "Senja Kota — Serambi Lo-Fi",
	})
	_, _ = reelSvc.Create(ctx, users["citra.dapur"], reel.CreateReelRequest{
		MediaID:    mediaFor("citra.dapur", sqlc.MediaKindReelVideo, "post-bunga-bandung.jpg", 1080, 1920),
		Caption:    "Pagi cerah di pasar bunga Lembang sebelum belanja bahan dapur.",
		Category:   &catWisata,
		AudioTitle: "Pagi Lembang — Akustik",
	})

	// Stories (active 24h) + 1 Highlight.
	sNadia, _ := storySvc.Create(ctx, users["nadiaputri.id"], story.CreateStoryRequest{
		MediaID:    mediaFor("nadiaputri.id", sqlc.MediaKindStoryMedia, "post-keramik.jpg", 1080, 1920),
		MusicTitle: "Pagi di Studio",
		Audience:   "all",
	})
	_, _ = storySvc.Create(ctx, users["tarilestari"], story.CreateStoryRequest{
		MediaID:    mediaFor("tarilestari", sqlc.MediaKindStoryMedia, "story-tari.jpg", 1080, 1920),
		MusicTitle: "Kopi Tubruk",
		Audience:   "all",
		Poll: &story.CreatePollInput{
			Question: "Pagi ini tim mana?",
			Options:  []string{"Kopi tubruk", "Es kopi susu"},
		},
	})
	_, _ = storySvc.Create(ctx, users["raka.motret"], story.CreateStoryRequest{
		MediaID:    mediaFor("raka.motret", sqlc.MediaKindStoryMedia, "post-uluwatu.jpg", 1080, 1920),
		MusicTitle: "Ombak Uluwatu",
		Audience:   "all",
	})
	if sNadia != nil {
		coverID := mediaFor("nadiaputri.id", sqlc.MediaKindStoryMedia, "post-keramik.jpg", 1080, 1920)
		_, _ = storySvc.CreateHighlight(ctx, users["nadiaputri.id"], story.CreateHighlightRequest{
			Title:        "Studio",
			CoverMediaID: &coverID,
			StoryIDs:     []uuid.UUID{sNadia.ID},
		})
	}

	// Notes 24h.
	_, _ = chatSvc.UpsertMyNote(ctx, users["nadiaputri.id"], chat.UpsertNoteRequest{Content: "Ngopi di studio hari ini ☕", MusicTitle: "Fourtwnty - Zona Nyaman"})
	_, _ = chatSvc.UpsertMyNote(ctx, users["tarilestari"], chat.UpsertNoteRequest{Content: "Glasir gelombang baru siap!"})
	_, _ = chatSvc.UpsertMyNote(ctx, users["raka.motret"], chat.UpsertNoteRequest{Content: "Hunting golden hour di Jogja"})

	// Direct Messages between Nadia <-> Tari & Raka, plus Alwin <-> Tari if present.
	convTari, err := chatSvc.OpenDirectConversation(ctx, users["nadiaputri.id"], users["tarilestari"])
	if err == nil {
		_, _ = chatSvc.SendMessage(ctx, users["tarilestari"], convTari, chat.SendMessageRequest{
			MsgType: "text", Body: "Nad, cangkir stoneware-nya jadi mampir ambil sore ini?",
		})
		_, _ = chatSvc.SendMessage(ctx, users["nadiaputri.id"], convTari, chat.SendMessageRequest{
			MsgType: "text", Body: "Jadi dong Tar! Sekalian bawa klepon ya 😄",
		})
	}
	if alwinUser, err := q.GetUserByUsername(ctx, "alwin"); err == nil {
		if convAlwin, err := chatSvc.OpenDirectConversation(ctx, alwinUser.ID, users["tarilestari"]); err == nil {
			_, _ = chatSvc.SendMessage(ctx, users["tarilestari"], convAlwin, chat.SendMessageRequest{
				MsgType: "text", Body: "Halo Alwin! Selamat datang di Serambi 👋",
			})
		}
		_, _ = chatSvc.UpsertMyNote(ctx, alwinUser.ID, chat.UpsertNoteRequest{Content: "Eksplor Serambi bareng ☕"})
	}

	log.Println("seed completed successfully (password akun seed: Serambi123!)")
}

func ensureUser(ctx context.Context, q *sqlc.Queries, sp seedUserSpec, pwHash string) (uuid.UUID, error) {
	u, err := q.GetUserByUsername(ctx, sp.Username)
	if err == nil {
		return u.ID, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, err
	}
	created, err := q.CreateUser(ctx, sqlc.CreateUserParams{
		Username:     sp.Username,
		Email:        sp.Email,
		FullName:     sp.FullName,
		PasswordHash: pwHash,
	})
	if err != nil {
		return uuid.Nil, err
	}
	return created.ID, nil
}

func uploadAndRegisterMedia(
	ctx context.Context,
	q *sqlc.Queries,
	minioClient *minioutil.Client,
	ownerID uuid.UUID,
	kind sqlc.MediaKind,
	filename string,
	w, h int32,
) (uuid.UUID, error) {
	srcPath := filepath.Join(seedImagesDir, filename)
	info, err := os.Stat(srcPath)
	if err != nil {
		return uuid.Nil, fmt.Errorf("stat %s: %w", srcPath, err)
	}

	mediaID := uuid.New()
	objectKey := fmt.Sprintf("seed/%s/%s-%s", ownerID, mediaID.String()[:8], filename)
	if err := minioClient.UploadFile(ctx, objectKey, srcPath, "image/jpeg"); err != nil {
		return uuid.Nil, err
	}

	if _, err := q.CreateMediaAsset(ctx, sqlc.CreateMediaAssetParams{
		ID:        mediaID,
		OwnerID:   ownerID,
		Kind:      kind,
		MimeType:  "image/jpeg",
		RawKey:    objectKey,
		Width:     w,
		Height:    h,
		SizeBytes: info.Size(),
	}); err != nil {
		return uuid.Nil, err
	}

	if _, err := q.MarkMediaAssetReady(ctx, sqlc.MarkMediaAssetReadyParams{
		ID:           mediaID,
		OwnerID:      ownerID,
		ProcessedKey: &objectKey,
		SizeBytes:    info.Size(),
	}); err != nil {
		return uuid.Nil, err
	}

	return mediaID, nil
}
