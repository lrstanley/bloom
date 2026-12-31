# c
load("@rules_go//go:def.bzl", "go_library")
def _impl(ctx):
    """docs"""
    if ctx.attr.n > 1 and not None:
        return [DefaultInfo(files = depset())]
go_library(name = "a", srcs = glob(["*.go"]))
