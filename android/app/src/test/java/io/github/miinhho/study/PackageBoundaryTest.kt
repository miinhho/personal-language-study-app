package io.github.miinhho.study

import java.io.File
import org.junit.Assert.assertTrue
import org.junit.Test

class PackageBoundaryTest {
    @Test
    fun sharedComponentsDoNotDependOnScreensOrFormImportCycles() {
        val root = File("src/main/java/io/github/miinhho/study")
        val packages = root.listFiles().orEmpty().filter { it.isDirectory }.map { it.name }.toSet()
        val shared = setOf("model", "textbook", "data", "ui", "audio", "analytics")
        val screens = setOf("chat", "grammar", "kanji", "books", "practice", "review", "arrange", "settings")
        assertTrue("Missing production sources under $root", packages.containsAll(shared))
        val imports = packages.associateWith { mutableSetOf<String>() }.toMutableMap()
        val errors = mutableListOf<String>()
        // Root files wire the app. Track dependencies between its subpackages.
        for (file in root.walkTopDown().filter { it.extension == "kt" }) {
            val source = file.relativeTo(root).invariantSeparatorsPath
            val owner = source.substringBefore('/')
            file.forEachLine { line ->
                val target = line.substringAfter("import io.github.miinhho.study.", "").substringBefore('.')
                if (target in packages && owner != target) imports[owner]?.add(target)
                if ((owner in shared && target in screens) ||
                    (owner == "expression" && target in screens && target != "kanji") ||
                    (owner != "analytics" && line.startsWith("import com.posthog."))) {
                    errors += "$source → $line"
                }
            }
        }
        assertTrue(errors.joinToString("\n"), errors.isEmpty())
        while (imports.isNotEmpty()) {
            val leaves = imports.filterValues { it.isEmpty() }.keys
            assertTrue("Import cycle in $imports", leaves.isNotEmpty())
            imports.keys.removeAll(leaves)
            imports.values.forEach { it.removeAll(leaves) }
        }
    }
}
