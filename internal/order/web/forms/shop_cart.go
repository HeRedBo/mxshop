package forms

type CartItemForm struct {
	GoodsID int32 `form:"goods" json:"goods" binding:"required"`
	Nums    int32 `form:"nums" json:"nums" binding:"required,min=1"`
}

type CartItemUpdateForm struct {
	Nums    int32 `form:"nums" json:"nums" binding:"required,min=1"`
	Checked *bool `form:"checked" json:"checked"`
}
