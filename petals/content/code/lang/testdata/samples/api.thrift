// c
namespace go api
struct User { 1: required i64 id, 2: optional string name = "a" }
service Users { User get(1: i64 id) throws (1: NotFound e) }
