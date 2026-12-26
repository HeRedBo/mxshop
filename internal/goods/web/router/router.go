package router

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/HeRedBo/mxshop/internal/goods/web/handler"
	goodsmiddleware "github.com/HeRedBo/mxshop/internal/goods/web/middleware"
	usermiddleware "github.com/HeRedBo/mxshop/internal/user/web/middleware"
	"github.com/HeRedBo/mxshop/pkg/metrics"
	pkgmiddleware "github.com/HeRedBo/mxshop/pkg/middleware"
	"github.com/HeRedBo/mxshop/pkg/ratelimit"
	"github.com/HeRedBo/mxshop/pkg/tracing"
)

func New(h *handler.Handler, jwtKey []byte, serviceName string) *gin.Engine {
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(pkgmiddleware.Cors())
	r.Use(tracing.GinMiddleware(serviceName))
	r.Use(metrics.GinMiddleware())

	r.GET("/healthz", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})
	r.GET("/metrics", metrics.Handler())

	auth := usermiddleware.JWTAuth(jwtKey)
	admin := goodsmiddleware.IsAdminAuth()

	goods := r.Group("/g/v1/goods")
	{
		goods.GET("", ratelimit.GinMiddleware("goods-list"), h.GoodsList)
		goods.GET("/search", h.GoodsList)
		goods.GET("/:id", h.GoodsDetail)
		goods.GET("/:id/stocks", h.GoodsStocks)
		goods.POST("", auth, admin, h.GoodsCreate)
		goods.PUT("/:id", auth, admin, h.GoodsUpdate)
		goods.PATCH("/:id", auth, admin, h.GoodsUpdateStatus)
		goods.DELETE("/:id", auth, admin, h.GoodsDelete)
	}

	categorys := r.Group("/g/v1/categorys")
	{
		categorys.GET("", h.CategoryList)
		categorys.GET("/:id", h.CategoryDetail)
		categorys.POST("", auth, admin, h.CategoryCreate)
		categorys.PUT("/:id", auth, admin, h.CategoryUpdate)
		categorys.DELETE("/:id", auth, admin, h.CategoryDelete)
	}

	brands := r.Group("/g/v1/brands")
	{
		brands.GET("", h.BrandList)
		brands.POST("", auth, admin, h.NewBrand)
		brands.PUT("/:id", auth, admin, h.UpdateBrand)
		brands.DELETE("/:id", auth, admin, h.DeleteBrand)
	}

	categoryBrands := r.Group("/g/v1/categorybrands")
	{
		categoryBrands.GET("", h.CategoryBrandList)
		categoryBrands.GET("/:id", h.GetCategoryBrandList)
		categoryBrands.POST("", auth, admin, h.NewCategoryBrand)
		categoryBrands.PUT("/:id", auth, admin, h.UpdateCategoryBrand)
		categoryBrands.DELETE("/:id", auth, admin, h.DeleteCategoryBrand)
	}

	banners := r.Group("/g/v1/banners")
	{
		banners.GET("", h.BannerList)
		banners.POST("", auth, admin, h.BannerCreate)
		banners.PUT("/:id", auth, admin, h.BannerUpdate)
		banners.DELETE("/:id", auth, admin, h.BannerDelete)
	}

	return r
}
