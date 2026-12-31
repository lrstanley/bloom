interface User<T = string> { readonly id: number; name?: string }
export type Id = User["id"] | never;
@Component({ selector: 'app' })
export class App implements OnInit {
  constructor(private http: Http) { super(); }
  get<T>(x: unknown): asserts x is T { return x as T; }
}
enum Color { Red = "RED" }
