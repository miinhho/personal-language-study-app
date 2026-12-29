package io.github.miinhho.study.sync

import io.github.miinhho.study.data.StudyRepository
import java.io.File
import java.io.InputStreamReader
import java.io.RandomAccessFile
import java.security.DigestInputStream
import java.security.MessageDigest
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.withContext

internal const val PART_BYTES = 512 * 1024

internal data class RestoreManifest(val count: Long, val sha256: String)

internal interface RestoreTransport {
    // A null manifest means the request was durably submitted but the PC hasn't responded.
    suspend fun request(id: String): RestoreManifest?
    suspend fun part(id: String, index: Long): ByteArray
    suspend fun finish(id: String, applied: Boolean)
}

internal class IncompleteHistory : Exception()

internal enum class RestoreResult { COMPLETE, WAITING, INCOMPLETE, INVALID }

// Room's applied marker and the imported rows commit together. A lost network
// response after that point must retry only the receipt, never the import.
internal suspend fun restore(
    repository: StudyRepository,
    transport: RestoreTransport,
    cache: File,
    applying: () -> Unit = {},
): RestoreResult = withContext(Dispatchers.IO) {
    val request = repository.restoreRequest() ?: return@withContext RestoreResult.COMPLETE
    if (request.status == "finished" || request.status == "empty") return@withContext RestoreResult.COMPLETE
    val id = request.id
    require(id.matches(Regex("[0-9a-f]{32}")))
    val file = File(cache, "study-restore-$id.tmp")
    if (request.status == "requested") {
        try {
            val manifest = transport.request(id) ?: return@withContext RestoreResult.WAITING
            download(file, manifest) { index ->
                ensureActive()
                transport.part(id, index)
            }
            ensureActive()
            if (repository.restoreRequest() == request) {
                applying()
                InputStreamReader(file.inputStream(), Charsets.UTF_8.newDecoder()).buffered().use { reader ->
                    repository.applyRestore(id, reader.lineSequence())
                }
            }
        } catch (_: IncompleteHistory) {
            return@withContext RestoreResult.INCOMPLETE
        } catch (_: IllegalArgumentException) {
            file.delete()
            return@withContext RestoreResult.INVALID
        }
    }
    file.delete()
    val current = repository.restoreRequest()
    if (current?.id == id && current.status in setOf("applied", "appliedEmpty", "cancelled")) {
        transport.finish(id, applied = current.status != "cancelled")
        repository.finishRestore(id)
    }
    RestoreResult.COMPLETE
}

// Only resume at a complete boundary. Verify the entire private cache file
// before opening a Room transaction, including bytes written by an earlier worker.
internal suspend fun download(file: File, manifest: RestoreManifest, read: suspend (Long) -> ByteArray) {
    require(manifest.count in 0..Int.MAX_VALUE.toLong())
    require(manifest.sha256.matches(Regex("[0-9a-f]{64}")))
    RandomAccessFile(file, "rw").use { out ->
        val start = minOf(out.length() / PART_BYTES, manifest.count)
        out.setLength(start * PART_BYTES)
        out.seek(out.length())
        for (index in start until manifest.count) {
            val bytes = read(index)
            require(bytes.size in 1..PART_BYTES)
            require(index == manifest.count - 1 || bytes.size == PART_BYTES)
            out.write(bytes)
        }
    }
    val digest = MessageDigest.getInstance("SHA-256")
    DigestInputStream(file.inputStream(), digest).use { input ->
        val buffer = ByteArray(64 * 1024)
        while (input.read(buffer) != -1) Unit
    }
    val actual = digest.digest().joinToString("") { "%02x".format(it) }
    if (actual != manifest.sha256) {
        file.delete()
        throw IllegalArgumentException("Invalid restore digest")
    }
}
