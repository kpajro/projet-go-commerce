// Package store définit les interfaces de persistance. Les handlers HTTP ne
// dépendent que de ces interfaces : l'implémentation PostgreSQL se trouve
// dans store/postgres, et les tests peuvent fournir de faux stores en mémoire.
//
// Toutes les méthodes renvoient les erreurs de domain (ErrNotFound,
// ErrEmailTaken, ErrInvalidCode…) pour que l'API les traduise en codes HTTP.
//
// Répartition (voir PLAN.md § 7.2) : un fichier postgres par interface.
//   - Users, Products, Carts, Orders (lecture + checkout) : RETR0
//   - méthodes d'administration (CRUD users/produits, commandes admin) : kpajro,
//     dans des interfaces séparées (AdminUsers, AdminProducts…) à ajouter ici.
package store

import (
	"context"
	"time"

	"github.com/pajro/pgo/internal/domain"
)

// UserCredentials associe un utilisateur à son hash de mot de passe.
// Ne doit jamais sortir du serveur.
type UserCredentials struct {
	User         domain.User
	PasswordHash string
}

// Users gère les comptes et l'authentification.
type Users interface {
	// CreateUser crée un compte non confirmé. ErrEmailTaken si l'email existe.
	CreateUser(ctx context.Context, email, passwordHash string, role domain.Role, confirmationCode string) (domain.User, error)
	// UserByEmail renvoie le compte et son hash. ErrNotFound s'il n'existe pas.
	UserByEmail(ctx context.Context, email string) (UserCredentials, error)
	// UserByID renvoie un compte. ErrNotFound s'il n'existe pas.
	UserByID(ctx context.Context, id int64) (domain.User, error)
	// ConfirmUser valide le compte si le code correspond. ErrInvalidCode sinon.
	ConfirmUser(ctx context.Context, email, code string) error
	// SetResetCode enregistre un code de réinitialisation. ErrNotFound si l'email est inconnu.
	SetResetCode(ctx context.Context, email, code string, expiresAt time.Time) error
	// ResetPassword remplace le mot de passe si le code est bon et non expiré. ErrInvalidCode sinon.
	ResetPassword(ctx context.Context, email, code, passwordHash string, now time.Time) error
}

// Products expose le catalogue en lecture.
type Products interface {
	// SearchProducts filtre, trie et pagine le catalogue (filtre déjà normalisé).
	SearchProducts(ctx context.Context, f domain.ProductFilter) (domain.ProductPage, error)
	// ProductByRef accepte l'ID métier (PDT-XXXXXX) ou l'ID numérique.
	ProductByRef(ctx context.Context, ref string) (domain.Product, error)
	// Categories liste les catégories distinctes, triées.
	Categories(ctx context.Context) ([]string, error)
}

// Carts gère le panier actif (un seul par utilisateur, créé à la volée).
// Chaque méthode renvoie le panier à jour, totaux calculés.
type Carts interface {
	ActiveCart(ctx context.Context, userID int64) (domain.Cart, error)
	// AddCartItems ajoute des lignes ; une ligne d'un produit déjà présent cumule la quantité.
	AddCartItems(ctx context.Context, userID int64, lines []domain.OrderLine) (domain.Cart, error)
	// SetCartItemQuantity fixe la quantité ; 0 supprime la ligne.
	SetCartItemQuantity(ctx context.Context, userID, productID int64, quantity int) (domain.Cart, error)
	RemoveCartItem(ctx context.Context, userID, productID int64) (domain.Cart, error)
}

// Orders gère les commandes. C'est le point de couplage RETR0 / kpajro :
// le checkout client et la création admin partagent la même transaction.
type Orders interface {
	// CreateOrder crée une commande « pending » à partir de lignes (usage admin).
	CreateOrder(ctx context.Context, userID int64, lines []domain.OrderLine) (domain.Order, error)
	// CreateOrderFromCart convertit le panier actif en commande « pending » et
	// vide le panier, dans une seule transaction. ErrCartEmpty si le panier est vide.
	CreateOrderFromCart(ctx context.Context, userID int64) (domain.Order, error)
	// OrderForUser renvoie une commande (CMD-… ou id) appartenant à l'utilisateur.
	OrderForUser(ctx context.Context, userID int64, ref string) (domain.Order, error)
	// OrderByRef renvoie n'importe quelle commande (usage admin).
	OrderByRef(ctx context.Context, ref string) (domain.Order, error)
	// OrdersByUser liste les commandes d'un utilisateur, la plus récente d'abord.
	OrdersByUser(ctx context.Context, userID int64) ([]domain.Order, error)
	// AllOrders liste toutes les commandes (usage admin).
	AllOrders(ctx context.Context) ([]domain.Order, error)
	// UpdateOrderStatus applique une transition validée par domain.CheckTransition.
	UpdateOrderStatus(ctx context.Context, orderID int64, to domain.OrderStatus, reason string) (domain.Order, error)
	// RecordPayment enregistre un paiement ; s'il est capturé, la commande passe à « paid ».
	RecordPayment(ctx context.Context, orderID int64, p domain.Payment) (domain.Order, error)
}

// ---------- administration (kpajro) ----------

// AdminProducts gère le catalogue côté administration (F8).
type AdminProducts interface {
	// CreateProduct crée un produit avec un ID métier PDT-… généré.
	CreateProduct(ctx context.Context, p domain.ProductPatch) (domain.Product, error)
	// UpdateProduct modifie les champs non nil. ErrNotFound si le produit n'existe pas.
	UpdateProduct(ctx context.Context, id int64, p domain.ProductPatch) (domain.Product, error)
	// DeleteProduct supprime le produit (et ses lignes de panier) ; les
	// commandes passées gardent leur copie du nom et du prix.
	DeleteProduct(ctx context.Context, id int64) error
}

// AdminUsers gère les comptes côté administration (F7).
type AdminUsers interface {
	ListUsers(ctx context.Context) ([]domain.User, error)
	// AdminCreateUser crée un compte avec le rôle et l'état de confirmation choisis.
	AdminCreateUser(ctx context.Context, email, passwordHash string, role domain.Role, confirmed bool) (domain.User, error)
	// UpdateUser modifie l'email et/ou le rôle (nil = inchangé).
	UpdateUser(ctx context.Context, id int64, email *string, role *domain.Role) (domain.User, error)
	// DeleteUser supprime un compte. domain.ErrUserHasOrders s'il a des commandes.
	DeleteUser(ctx context.Context, id int64) error
	// ForceConfirmUser confirme un compte sans code.
	ForceConfirmUser(ctx context.Context, id int64) (domain.User, error)
}

// AdminStats fournit les indicateurs du tableau de bord.
type AdminStats interface {
	Stats(ctx context.Context) (domain.Stats, error)
}
