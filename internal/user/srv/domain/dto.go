package domain

type CreateUserDTO struct {
	NickName string
	Password string
	Mobile   string
}

type UpdateUserDTO struct {
	ID       int32
	NickName string
	Gender   string
	BirthDay uint64
}

type PageQuery struct {
	Page     int
	PageSize int
}

type UserListDTO struct {
	Total int64
	Items []*User
}
