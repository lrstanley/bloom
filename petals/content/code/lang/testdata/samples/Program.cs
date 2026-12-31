using System;
namespace App;
#region x
/// <summary>Doc</summary>
public record Person(string Name, int Age) {
    string Path => @"C:\dir\""quoted""";
    string Hello => $"Hi {Name} \t";
    var t = """
      raw "text"
      """;
    async Task<int> Run() => await Task.FromResult(MAX_SIZE ?? 1);
}
