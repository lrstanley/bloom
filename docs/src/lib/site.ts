/** Where the site is published, with a trailing slash. Pages are served from its root. */
export const SITE_URL = "https://bloomfx.dev/";

/** Prefixes a root-relative path with the base path, for plain links to files in public/. */
export function withBase(path: string) {
    return import.meta.env.BASE_URL.replace(/\/$/, "") + path;
}

/** The repository the Go modules are fetched from. */
export const REPO_URL = "https://github.com/lrstanley/bloom";

interface GoModule {
    path: string;
    dir?: string;
}

/**
 * The Go modules in the repository, by their vanity import path. A module that isn't at the repository's root needs its
 * directory, which is also the prefix of its version tags (e.g. petals/v1.2.3).
 */
const GO_MODULES: GoModule[] = [{ path: "bloomfx.dev/bloom" }, { path: "bloomfx.dev/petals", dir: "petals" }];

/**
 * The Go modules inside a module of GO_MODULES that has a directory. Go can't find them by that module's tag, as it puts
 * the directory after the rest of the path (e.g. content/data/yaml/petals). It also rejects a page with two tags that
 * match. So each has a page of its own at its import path, with only its own tags, which postbuild.ts writes.
 */
export const NESTED_GO_MODULES: GoModule[] = [
    { path: "bloomfx.dev/petals/content/data/yaml", dir: "petals/content/data/yaml" },
    { path: "bloomfx.dev/petals/content/code/syntax/chroma", dir: "petals/content/code/syntax/chroma" },
    { path: "bloomfx.dev/petals/content/code/syntax/glint", dir: "petals/content/code/syntax/glint" },
    { path: "bloomfx.dev/petals/content/code/syntax/crayon", dir: "petals/content/code/syntax/crayon" },
    { path: "bloomfx.dev/petals/media/terminal/cvt", dir: "petals/media/terminal/cvt" },
];

/** The go-import and go-source meta tags of a module. */
export function goMeta({ path, dir }: GoModule) {
    const root = dir ? `/${dir}` : "";
    return [
        // go 1.25 and later read the directory, the optional last field.
        { name: "go-import", content: `${path} git ${REPO_URL}${dir ? ` ${dir}` : ""}` },
        {
            name: "go-source",
            content: `${path} ${REPO_URL} ${REPO_URL}/tree/master${root}{/dir} ${REPO_URL}/blob/master${root}{/dir}/{file}#L{line}`,
        },
    ];
}

/**
 * The meta tags of every module of GO_MODULES. Every page, the 404 page included, carries all of
 * them, which is all `go get` needs: it reads only the <head>, even of a 404, and uses the tag whose path is a prefix of
 * the one it wants. postbuild.ts fails the build if a page is missing any.
 */
export const GO_META = GO_MODULES.flatMap(goMeta);
