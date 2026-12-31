package a.b;
@Override
public final class Main<T extends Object> implements Runnable {
    private static final int MAX_SIZE = 10_000L;
    /** Doc. */
    public void run(String... args) throws IOException {
        var text = """
            Hello "there"
            """;
        System.out.println(new Main<>(text) + 'c' + 1.0f);
    }
}
