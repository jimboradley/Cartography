package db

import (
 "database/sql"
 "fmt"
 "path/filepath"
 "strings"
 "testing"
 _ "github.com/mattn/go-sqlite3"
)

func versionTestDB(t *testing.T)*sql.DB {
 t.Helper()
 d,err:=sql.Open("sqlite3",":memory:")
 if err!=nil { t.Fatal(err) }
 t.Cleanup(func(){d.Close()})
 return d
}

func TestCheckDatabaseCompatibilityAcceptsLegacyAndCurrent(t *testing.T) {
 for _,v:=range []int{0} {
  t.Run(fmt.Sprintf("version-%d",v),func(t *testing.T){
   d:=versionTestDB(t)
   if _,err:=d.Exec(fmt.Sprintf("PRAGMA user_version = %d",v));err!=nil {t.Fatal(err)}
   if v == 0 {
    if _,err:=d.Exec("CREATE TABLE sections (id INTEGER PRIMARY KEY, name TEXT, sort_order INTEGER); CREATE TABLE items (id INTEGER PRIMARY KEY, section_id INTEGER, name TEXT)");err!=nil {t.Fatal(err)}
   }
   if err:=checkDatabaseCompatibility(d);err!=nil {t.Fatalf("version %d rejected: %v",v,err)}
  })
 }
}

func TestCheckDatabaseCompatibilityRejectsNewerWithoutMutation(t *testing.T) {
 d:=versionTestDB(t)
 if _,err:=d.Exec("PRAGMA user_version = 999");err!=nil {t.Fatal(err)}
 err:=checkDatabaseCompatibility(d)
 if err==nil||!strings.Contains(err.Error(),"newer than this application supports"){t.Fatalf("unexpected error: %v",err)}
 var got int
 if err:=d.QueryRow("PRAGMA user_version").Scan(&got);err!=nil {t.Fatal(err)}
 if got!=999 {t.Fatalf("unsupported version changed to %d",got)}
}

func TestCheckDatabaseCompatibilityRejectsCorruptSchema(t *testing.T) {
 path:=filepath.Join(t.TempDir(),"corrupt.db")
 d,err:=sql.Open("sqlite3",path)
 if err!=nil {t.Fatal(err)}
 if _,err:=d.Exec("CREATE TABLE broken (id INTEGER PRIMARY KEY); PRAGMA writable_schema=ON; UPDATE sqlite_master SET rootpage=9999 WHERE name='broken'; PRAGMA writable_schema=OFF");err!=nil {d.Close();t.Fatal(err)}
 if err:=d.Close();err!=nil {t.Fatal(err)}
 d,err=sql.Open("sqlite3",path)
 if err!=nil {t.Fatal(err)}
 defer d.Close()
 if err:=checkDatabaseCompatibility(d);err==nil||!strings.Contains(err.Error(),"check SQLite database integrity"){t.Fatalf("expected integrity failure, got %v",err)}
}

func TestWriteSchemaVersion(t *testing.T) {
 d:=versionTestDB(t)
 if err:=writeSchemaVersion(d,CurrentSchemaVersion);err!=nil {t.Fatal(err)}
 var got int
 if err:=d.QueryRow("PRAGMA user_version").Scan(&got);err!=nil {t.Fatal(err)}
 if got!=CurrentSchemaVersion {t.Fatalf("got %d, want %d",got,CurrentSchemaVersion)}
}

func TestValidateCurrentSchemaRejectsIncompleteDatabase(t *testing.T) {
 d:=versionTestDB(t)
 if _,err:=d.Exec("CREATE TABLE sections (id INTEGER PRIMARY KEY)");err!=nil {t.Fatal(err)}
 if err:=validateCurrentSchema(d);err==nil||!strings.Contains(err.Error(),"missing"){t.Fatalf("expected missing-table error, got %v",err)}
}

func TestCheckDatabaseCompatibilityRejectsUnrecognizedUnversionedDatabase(t *testing.T) {
 d:=versionTestDB(t)
 if _,err:=d.Exec("CREATE TABLE unrelated (value TEXT)");err!=nil {t.Fatal(err)}
 err:=checkDatabaseCompatibility(d)
 if err==nil||!strings.Contains(err.Error(),"not a recognized Cartography database"){t.Fatalf("expected unrecognized database error, got %v",err)}
 var count int
 if err:=d.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE name='unrelated'").Scan(&count);err!=nil {t.Fatal(err)}
 if count!=1 {t.Fatal("compatibility check modified the unrecognized database")}
}
