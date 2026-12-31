# c
@load base/protocols/http
module App;
export { const port_n = 80/tcp &redef; }
event connection(c: connection)
	{
	if ( c$id$resp_h == 10.0.0.1 ) print fmt("hi %s", c$uid), T;
	}
