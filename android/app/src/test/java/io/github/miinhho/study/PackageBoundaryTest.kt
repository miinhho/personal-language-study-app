package io.github.miinhho.study

import java.io.File
import org.junit.Assert.assertTrue
import org.junit.Test

class PackageBoundaryTest {
    @Test
    fun sharedComponentsDoNotImportFeatureScreens() {
        val root = File("src/main/java/io/github/miinhho/study")
        val features = setOf("chat", "grammar", "books", "practice", "review", "arrange", "settings")
        val shared = setOf("model", "textbook", "data", "ui", "audio", "expression", "analytics")
        val files = root.walkTopDown().filter { it.extension == "kt" }.toList()
        assertTrue("Missing production sources under $root", files.isNotEmpty())
        val errors = mutableListOf<String>()
        for (file in files) {
            val source = file.relativeTo(root).invariantSeparatorsPath
            val owner = source.substringBefore('/')
            file.forEachLine { line ->
                val target = line.substringAfter("import io.github.miinhho.study.", "").substringBefore('.')
                if ((owner in shared && target in features) ||
                    (owner == "grammar" && target == "chat") ||
                    (owner == "review" && target == "chat") ||
                    (owner != "analytics" && line.startsWith("import com.posthog."))) {
                    errors += "$source → $line"
                }
            }
        }
        assertTrue(errors.joinToString("\n"), errors.isEmpty())
    }
}
