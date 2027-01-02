package io.github.miinhho.study.sync

import android.app.Activity
import android.content.Context
import androidx.credentials.CredentialManager
import androidx.credentials.GetCredentialRequest
import com.google.android.libraries.identity.googleid.GetGoogleIdOption
import com.google.android.libraries.identity.googleid.GoogleIdTokenCredential
import com.google.firebase.FirebaseApp
import com.google.firebase.FirebaseOptions
import com.google.firebase.auth.FirebaseAuth
import com.google.firebase.auth.GoogleAuthProvider
import com.google.firebase.firestore.FirebaseFirestore
import com.google.firebase.firestore.FirebaseFirestoreSettings
import com.google.firebase.firestore.MemoryCacheSettings
import com.google.firebase.messaging.FirebaseMessaging
import io.github.miinhho.study.BuildConfig
import io.github.miinhho.study.R
import io.github.miinhho.study.data.StudyRepository
import java.util.Base64
import kotlinx.coroutines.NonCancellable
import io.github.miinhho.study.analytics.timer
import io.github.miinhho.study.analytics.Operation
import io.github.miinhho.study.analytics.awaitResponse
import kotlinx.coroutines.tasks.await
import kotlinx.coroutines.withContext

internal enum class SyncAccess {
    DISABLED, SIGN_IN, OWNER;

    companion object {
        fun resolve(owner: String, authenticatedUid: String?) = when {
            owner.isBlank() -> DISABLED
            owner == authenticatedUid -> OWNER
            else -> SIGN_IN
        }
    }
}

internal class SyncTargetMismatch : IllegalStateException("Sync destination differs from the stored database target")

internal class FirebaseSession private constructor(
    app: FirebaseApp,
    private val owner: String,
) {
    private val project = app.options.projectId
    private val auth = FirebaseAuth.getInstance(app)
    private val db by lazy {
        // Room owns the durable queue and the offline copy of downloaded practices.
        val db = FirebaseFirestore.getInstance(app)
        db.firestoreSettings = FirebaseFirestoreSettings.Builder()
            .setLocalCacheSettings(MemoryCacheSettings.newBuilder().build())
            .build()
        if (BuildConfig.DEBUG) db.useEmulator("127.0.0.1", 8080)
        db
    }

    init {
        if (BuildConfig.DEBUG) {
            auth.useEmulator("127.0.0.1", 9099)
        } else if (auth.currentUser != null && access != SyncAccess.OWNER) {
            auth.signOut()
        }
    }

    val access get() = SyncAccess.resolve(owner, auth.currentUser?.uid)
    @Volatile private var messagingStarted = false
    @Volatile private var targetVerified = false

    suspend fun signIn(activity: Activity) {
        val option = GetGoogleIdOption.Builder()
            .setFilterByAuthorizedAccounts(false)
            .setServerClientId(activity.getString(R.string.study_web_client_id))
            .build()
        val request = GetCredentialRequest.Builder().addCredentialOption(option).build()
        val result = CredentialManager.create(activity).getCredential(activity, request)
        val token = GoogleIdTokenCredential.createFrom(result.credential.data).idToken
        // The Firebase task outlives the activity. Finish the access check even
        // when the caller is cancelled after choosing the Google account.
        withContext(NonCancellable) {
            val login = auth.signInWithCredential(GoogleAuthProvider.getCredential(token, null)).awaitResponse(Operation.AUTH)
            val granted = SyncAccess.resolve(owner, login.user?.uid)
            if (granted != SyncAccess.OWNER) {
                auth.signOut()
                throw IllegalArgumentException("Unexpected owner")
            }
        }
    }

    suspend fun relay(repository: StudyRepository): FirestoreRelay {
        targetVerified = false
        if (BuildConfig.DEBUG) {
            // The local Auth emulator may have restarted since the last request.
            auth.signInWithCustomToken(emulatorToken()).await()
        }
        check(access == SyncAccess.OWNER)
        val destination = requireNotNull(project?.takeIf { it.isNotBlank() })
        check(owner.isNotBlank())
        if (!repository.bindSyncTarget(destination, owner)) throw SyncTargetMismatch()
        targetVerified = true
        if (!messagingStarted) refreshTopic()
        return FirestoreRelay(db, owner, repository)
    }

    fun refreshTopic() {
        if (BuildConfig.DEBUG || access != SyncAccess.OWNER || !targetVerified) return
        // A public topic carries a wake-up hint only. The worker always authenticates.
        messagingStarted = true
        val timer = Operation.TOPIC_SUBSCRIBE.timer()
        FirebaseMessaging.getInstance().subscribeToTopic("sync")
            .addOnFailureListener { messagingStarted = false }
            .addOnCompleteListener { if (!it.isCanceled) timer?.finish(it.exception) }
    }

    companion object {
        fun create(context: Context, emulatorKey: String = "demo-study-local-only"): FirebaseSession? {
            val options = FirebaseOptions.Builder()
            val uid: String
            if (BuildConfig.DEBUG) {
                uid = "study-owner"
                options.setApplicationId("1:1234567890:android:1234567890abcdef")
                    .setProjectId("demo-study")
                    .setApiKey(emulatorKey)
            } else {
                uid = context.getString(R.string.study_owner_uid)
                val project = context.getString(R.string.study_project_id)
                val app = context.getString(R.string.study_app_id)
                val key = context.getString(R.string.study_api_key)
                val sender = context.getString(R.string.study_sender_id)
                val client = context.getString(R.string.study_web_client_id)
                if (listOf(project, app, key, sender, client, uid).any { it.isBlank() }) return null
                options.setApplicationId(app).setProjectId(project).setApiKey(key).setGcmSenderId(sender)
            }
            return FirebaseSession(FirebaseApp.initializeApp(context, options.build()), uid)
        }
    }

    private fun emulatorToken(): String {
        check(BuildConfig.DEBUG)
        fun encode(input: String) = Base64.getUrlEncoder().withoutPadding().encodeToString(input.toByteArray())
        val header = encode("""{"alg":"none","typ":"JWT"}""")
        val body = encode("""{"uid":"$owner","aud":"https://identitytoolkit.googleapis.com/google.identity.identitytoolkit.v1.IdentityToolkit"}""")
        return "$header.$body."
    }
}
