import java.io.IOException;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.List;
import java.util.stream.Stream;

/** Checks the layout of the sources: no tabs, no trailing blanks, lines of at most 150 characters, a final newline. */
public final class FormatCheck {
    private FormatCheck() {
    }

    public static void main(String[] args) throws IOException {
        List<String> wrong = new ArrayList<>();
        try (Stream<Path> files = Files.walk(Path.of("."))) {
            for (Path file : files.filter(f -> f.toString().endsWith(".java") && !f.toString().contains("target"))
                    .sorted().toList()) {
                String text = Files.readString(file);
                if (!text.endsWith("\n")) {
                    wrong.add(file + ": no final newline");
                }
                List<String> lines = text.lines().toList();
                for (int i = 0; i < lines.size(); i++) {
                    String line = lines.get(i);
                    if (line.indexOf('\t') >= 0 || !line.equals(line.stripTrailing()) || line.length() > 150) {
                        wrong.add(file + ":" + (i + 1));
                    }
                }
            }
        }
        wrong.forEach(System.out::println);
        System.exit(wrong.isEmpty() ? 0 : 1);
    }
}
