// Commande seed : remplit la base avec un jeu de données de démonstration.
//
//	go run ./scripts/seed
//
// Crée (s'ils n'existent pas) un compte administrateur, un compte client
// confirmé, et 40 produits répartis dans 5 catégories. Relancer la commande
// ne crée pas de doublons. Les migrations sont appliquées au préalable.
package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"time"

	"github.com/pajro/pgo/internal/bizid"
	"github.com/pajro/pgo/internal/config"
	"github.com/pajro/pgo/internal/domain"
	"github.com/pajro/pgo/internal/security"
	"github.com/pajro/pgo/internal/store/postgres"
)

// Comptes de démonstration.
var accounts = []struct {
	email, password string
	role            domain.Role
}{
	{"admin@pgo.local", "admin1234", domain.RoleAdmin},
	{"client@pgo.local", "client1234", domain.RoleClient},
}

type product struct {
	name, description string
	priceHTC          float64
	stock             int
}

// catalogue de démonstration : 5 catégories × 8 produits.
var catalog = map[string][]product{
	"informatique": {
		{"Clavier mécanique TKL", "Clavier compact sans pavé numérique, switches tactiles, rétroéclairage blanc.", 74.99, 25},
		{"Souris sans fil ergonomique", "Souris verticale 6 boutons, autonomie 70 jours, Bluetooth et dongle USB.", 39.90, 40},
		{"Écran 27 pouces QHD", "Dalle IPS 2560×1440, 75 Hz, pied réglable en hauteur.", 249.00, 12},
		{"SSD NVMe 1 To", "Stockage M.2 PCIe 4.0, jusqu'à 7000 Mo/s en lecture.", 69.99, 60},
		{"Hub USB-C 7 en 1", "HDMI 4K, 3 ports USB-A, lecteur SD, charge 100 W.", 29.99, 80},
		{"Webcam Full HD", "Webcam 1080p 30 i/s avec micro stéréo et cache de confidentialité.", 44.90, 35},
		{"Tapis de souris XXL", "Tapis 90×40 cm, surface textile, base antidérapante.", 15.99, 100},
		{"Support d'ordinateur portable", "Support aluminium réglable sur 6 hauteurs, pliable.", 24.90, 45},
	},
	"audio": {
		{"Casque à réduction de bruit", "Casque circum-auriculaire, ANC hybride, 30 h d'autonomie.", 179.00, 18},
		{"Écouteurs sans fil", "Écouteurs intra-auriculaires, boîtier de charge, IPX4.", 59.99, 50},
		{"Enceinte Bluetooth portable", "Enceinte étanche IP67, 12 h d'autonomie, son 360°.", 49.90, 30},
		{"Micro USB à condensateur", "Micro cardioïde pour podcast et streaming, avec bras articulé.", 89.00, 15},
		{"Barre de son 2.1", "Barre de son avec caisson sans fil, HDMI ARC.", 199.00, 8},
		{"Platine vinyle", "Platine entraînement courroie, préampli intégré, sortie Bluetooth.", 149.00, 6},
		{"Ampli casque DAC", "DAC USB 32 bits / 384 kHz avec amplificateur casque.", 79.00, 20},
		{"Câble audio jack 3 m", "Câble jack 3,5 mm mâle-mâle, connecteurs plaqués or.", 7.99, 150},
	},
	"maison": {
		{"Lampe de bureau LED", "Lampe à intensité et température réglables, port USB de charge.", 34.90, 40},
		{"Bouilloire électrique", "Bouilloire 1,7 L, inox, arrêt automatique.", 29.90, 30},
		{"Cafetière à piston", "Cafetière 8 tasses en verre borosilicate.", 22.50, 25},
		{"Plaid polaire", "Plaid 150×200 cm, doux et lavable en machine.", 19.99, 60},
		{"Diffuseur d'huiles essentielles", "Diffuseur ultrasonique 300 ml, 7 couleurs.", 26.90, 35},
		{"Set de 3 boîtes hermétiques", "Boîtes de conservation en verre avec couvercles bambou.", 18.50, 50},
		{"Horloge murale silencieuse", "Horloge 30 cm, mouvement sans tic-tac.", 21.00, 20},
		{"Multiprise parafoudre", "Multiprise 6 prises + 2 USB, interrupteur, câble 2 m.", 27.99, 45},
	},
	"sport": {
		{"Tapis de yoga", "Tapis 183×61 cm, 6 mm, antidérapant, avec sangle.", 24.99, 40},
		{"Haltères réglables 2×10 kg", "Paire d'haltères à disques avec stop-disques.", 54.90, 15},
		{"Corde à sauter", "Corde à roulements, longueur réglable, poignées mousse.", 9.99, 80},
		{"Gourde isotherme 750 ml", "Gourde inox double paroi, 24 h froid / 12 h chaud.", 19.90, 70},
		{"Montre de sport GPS", "Montre GPS, cardio au poignet, 20 sports, 10 jours d'autonomie.", 129.00, 10},
		{"Bandes de résistance", "Lot de 5 bandes élastiques de résistances différentes.", 16.99, 55},
		{"Rouleau de massage", "Rouleau en mousse 33 cm pour la récupération musculaire.", 17.50, 30},
		{"Sac de sport 40 L", "Sac imperméable avec compartiment chaussures.", 32.00, 25},
	},
	"livres": {
		{"Le langage Go", "Introduction complète au langage Go et à sa bibliothèque standard.", 37.95, 20},
		{"Algorithmes, notions de base", "Les algorithmes fondamentaux expliqués pas à pas.", 32.00, 15},
		{"Clean Code (édition française)", "Les bonnes pratiques pour écrire du code lisible.", 35.00, 18},
		{"Réseaux informatiques", "Comprendre TCP/IP, HTTP, DNS et la sécurité réseau.", 42.00, 10},
		{"Bases de données relationnelles", "Modélisation, SQL et transactions.", 39.00, 12},
		{"La ligne de commande Linux", "Maîtriser le terminal et les scripts shell.", 29.90, 22},
		{"Design patterns", "Les patrons de conception orientés objet.", 44.00, 9},
		{"Sécurité des applications web", "OWASP, authentification, injections et bonnes pratiques.", 38.50, 14},
	},
}

func main() {
	cfg := config.Load()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	db, err := postgres.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	if err := postgres.Ping(ctx, db); err != nil {
		log.Fatal(err)
	}
	if err := postgres.Migrate(ctx, db); err != nil {
		log.Fatal(err)
	}

	if err := seedAccounts(ctx, db); err != nil {
		log.Fatal(err)
	}
	if err := seedProducts(ctx, db); err != nil {
		log.Fatal(err)
	}
	fmt.Println("Jeu de démonstration prêt.")
}

func seedAccounts(ctx context.Context, db *sql.DB) error {
	for _, a := range accounts {
		hash, err := security.HashPassword(a.password)
		if err != nil {
			return err
		}
		res, err := db.ExecContext(ctx, `
			INSERT INTO users (email, password_hash, role, is_confirmed)
			VALUES ($1, $2, $3, TRUE)
			ON CONFLICT (email) DO NOTHING`, a.email, hash, string(a.role))
		if err != nil {
			return fmt.Errorf("compte %s : %w", a.email, err)
		}
		if n, _ := res.RowsAffected(); n == 1 {
			fmt.Printf("Compte créé : %s / %s (%s)\n", a.email, a.password, a.role)
		} else {
			fmt.Printf("Compte déjà présent : %s\n", a.email)
		}
	}
	return nil
}

func seedProducts(ctx context.Context, db *sql.DB) error {
	created := 0
	for category, products := range catalog {
		for _, p := range products {
			var exists bool
			if err := db.QueryRowContext(ctx,
				`SELECT EXISTS (SELECT 1 FROM products WHERE name = $1)`, p.name).Scan(&exists); err != nil {
				return err
			}
			if exists {
				continue
			}
			id, err := bizid.New(bizid.Product)
			if err != nil {
				return err
			}
			if _, err := db.ExecContext(ctx, `
				INSERT INTO products (business_id, name, description, category, price_htc, stock)
				VALUES ($1, $2, $3, $4, $5, $6)`,
				id, p.name, p.description, category, p.priceHTC, p.stock); err != nil {
				return fmt.Errorf("produit %s : %w", p.name, err)
			}
			created++
		}
	}
	fmt.Printf("%d produit(s) créé(s).\n", created)
	return nil
}
