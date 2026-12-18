package db

import (
 "database/sql"
 "fmt"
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
 for _,v:=range []int{0,CurrentSchemaVersion} {
  t.Run(fmt.Sprintf("version-%d",v),func(t *testing.T){
   d:=versionTestDB(t)
   if _,err:=d.Exec(fmt.Sprintf("PRAGMA user_version = %d",v));err!=nil {t.Fatal(err)}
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
 d:=versionTestDB(t)
 if _,err:=d.Exec("CREATE TABLE broken (id INTEGER PRIMARY KEY); PRAGMA writable_schema=ON; UPDATE sqlite_master SET sql='not valid SQL' WHERE name='broken'; PRAGMA writable_schema=OFF");err!=nil {t.Fatal(err)}
 if err:=checkDatabaseCompatibility(d);err==nil||!strings.Contains(err.Error(),"integrity check failed"){t.Fatalf("expected integrity failure, got %v",err)}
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
 if err:=validateCurrentSchema(d);err==nil||!strings.Contains(err.Error(),"required table"){t.Fatalf("expected missing-table error, got %v",err)}
}
