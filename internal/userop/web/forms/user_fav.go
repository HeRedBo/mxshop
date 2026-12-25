package forms

type UserFavForm struct {
	GoodsID int32 `form:"goods" json:"goods" binding:"required"`
}
