// c
using Gtk;
public class App : Object {
    public string name { get; set; default = "a\n"; }
    public static int main (string[] args) {
        var app = new App (); print (@"n $(app.name) %d", 1);
        return 0;
    }
}
