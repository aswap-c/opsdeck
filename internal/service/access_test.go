package service

import (
	"strings"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"opsplatform/internal/model"
)

func TestUserCanAccessHostsByGroupGrant(t *testing.T) {
	dsn := "file:" + strings.ReplaceAll(t.Name(), "/", "_") + "_access?mode=memory&cache=shared"
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.User{}, &model.HostGroup{}, &model.Host{}, &model.AccessGrant{}); err != nil {
		t.Fatal(err)
	}
	op := model.User{Username: "op", Password: "x", Role: model.RoleOperator}
	admin := model.User{Username: "admin", Password: "x", Role: model.RoleAdmin}
	if err := db.Create(&op).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&admin).Error; err != nil {
		t.Fatal(err)
	}
	parent := model.HostGroup{Name: "父组"}
	if err := db.Create(&parent).Error; err != nil {
		t.Fatal(err)
	}
	child := model.HostGroup{Name: "子组", ParentID: &parent.ID}
	if err := db.Create(&child).Error; err != nil {
		t.Fatal(err)
	}
	host := model.Host{Name: "h1", IP: "10.0.0.1", Username: "root", GroupName: child.Name}
	other := model.Host{Name: "h2", IP: "10.0.0.2", Username: "root", GroupName: "其他组"}
	if err := db.Create(&host).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&other).Error; err != nil {
		t.Fatal(err)
	}

	ok, err := UserCanAccessHosts(db, "op", []uint{host.ID}, model.AccessView)
	if err != nil || ok {
		t.Fatalf("no grant must default deny: ok=%v err=%v", ok, err)
	}
	if err := db.Create(&model.AccessGrant{
		UserID: op.ID, TargetType: "group", TargetID: parent.ID,
		Permissions: model.AccessView | model.AccessConnect | model.AccessExecute, Enabled: true,
	}).Error; err != nil {
		t.Fatal(err)
	}
	ok, err = UserCanAccessHosts(db, "op", []uint{host.ID}, model.AccessExecute)
	if err != nil || !ok {
		t.Fatalf("child group host should be allowed: ok=%v err=%v", ok, err)
	}
	ok, err = UserCanAccessHosts(db, "op", []uint{other.ID}, model.AccessView)
	if err != nil || ok {
		t.Fatalf("unrelated host should be denied: ok=%v err=%v", ok, err)
	}
	ok, err = UserCanAccessHosts(db, "admin", []uint{other.ID}, model.AccessExecute)
	if err != nil || !ok {
		t.Fatalf("admin should bypass host grants: ok=%v err=%v", ok, err)
	}
	expired := time.Now().Add(-time.Hour)
	if err := db.Model(&model.AccessGrant{}).Where("user_id = ?", op.ID).Update("expires_at", expired).Error; err != nil {
		t.Fatal(err)
	}
	ok, err = UserCanAccessHosts(db, "op", []uint{host.ID}, model.AccessView)
	if err != nil || ok {
		t.Fatalf("expired grant should deny: ok=%v err=%v", ok, err)
	}
}
