package actions

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
)

// BoardSource says whose arrangement of a board a member sees.
type BoardSource string

const (
	MemberLayout  BoardSource = "member"
	TeamLayout    BoardSource = "team"
	DefaultLayout BoardSource = "default"
)

// ArrangedBoard is a board as one member sees it, where that arrangement
// comes from, and Spur's own arrangement to go back to.
type ArrangedBoard struct {
	Layout  models.Layout `json:"layout"`
	Source  BoardSource   `json:"source"`
	Default models.Layout `json:"default"`
}

// ArrangeBoard finds the layout a member sees: their own, else the team's,
// else Spur's. User 0 is nobody, such as a share link's visitor, who sees
// the team's. A stored layout is fitted to the widgets the board offers
// now, so a widget added in a later release shows up on saved boards too.
func ArrangeBoard(ctx context.Context, siteID uint32, userID int64, name string, offered models.Layout) (ArrangedBoard, error) {
	boards, err := model.Query[models.Board]().
		WhereEq("site_id", siteID).
		WhereEq("name", name).
		WhereGroup(func(q *model.Builder[models.Board]) *model.Builder[models.Board] {
			return q.WhereNull("user_id").OrWhereEq("user_id", userID)
		}).
		Get(ctx)
	if err != nil {
		return ArrangedBoard{}, err
	}

	arranged := ArrangedBoard{Layout: offered, Source: DefaultLayout, Default: offered}
	for _, board := range boards {
		if board.UserID != nil {
			return ArrangedBoard{Layout: board.Layout.V.Fit(offered), Source: MemberLayout, Default: offered}, nil
		}
		arranged.Layout, arranged.Source = board.Layout.V.Fit(offered), TeamLayout
	}

	return arranged, nil
}

// SaveMemberLayout keeps a member's own arrangement of a board.
func SaveMemberLayout(ctx context.Context, siteID uint32, userID int64, name string, layout models.Layout) error {
	return saveLayout(ctx, boardsOf(siteID, &userID, name), siteID, &userID, name, layout)
}

// ShareLayout makes an arrangement the team's. The member who shares it
// follows the team's board from then on, so their own copy goes.
func ShareLayout(ctx context.Context, siteID uint32, userID int64, name string, layout models.Layout) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		if err := saveLayout(ctx, boardsOf(siteID, nil, name), siteID, nil, name, layout); err != nil {
			return err
		}

		return ForgetMemberLayout(ctx, siteID, userID, name)
	})
}

// ForgetMemberLayout drops a member's own arrangement, so they see the
// team's again, or Spur's when the team has none.
func ForgetMemberLayout(ctx context.Context, siteID uint32, userID int64, name string) error {
	_, err := boardsOf(siteID, &userID, name).Delete(ctx)

	return err
}

func saveLayout(ctx context.Context, existing *model.Builder[models.Board], siteID uint32, userID *int64, name string, layout models.Layout) error {
	board, err := existing.First(ctx)
	if db.IsNotFound(err) {
		return model.Create(ctx, &models.Board{SiteID: int64(siteID), UserID: userID, Name: name, Layout: db.NewJSON(layout)})
	}
	if err != nil {
		return err
	}

	return model.Update(ctx, &board, db.Values{"layout": db.NewJSON(layout)})
}

func boardsOf(siteID uint32, userID *int64, name string) *model.Builder[models.Board] {
	query := model.Query[models.Board]().WhereEq("site_id", siteID).WhereEq("name", name)
	if userID == nil {
		return query.WhereNull("user_id")
	}

	return query.WhereEq("user_id", *userID)
}
