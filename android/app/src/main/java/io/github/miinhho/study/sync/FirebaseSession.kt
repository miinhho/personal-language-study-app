package io.github.miinhho.study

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
import java.util.Base64
import kotlinx.coroutines.tasks.await

internal class FirebaseSession private constructor(
    app: FirebaseApp,
    private val owner: String,
) {
    private val auth = FirebaseAuth.getInstance(app)
    private val db = FirebaseFirestore.getInstance(app)

    init {
        // Room owns the durable queue and the offline copy of downloaded practices.
        db.firestoreSettings = FirebaseFirestoreSettings.Builder()
            .setLocalCacheSettings(MemoryCacheSettings.newBuilder().build())
            .build()
        if (BuildConfig.DEBUG) {
            auth.useEmulator("127.0.0.1", 9099)
            db.useEmulator("127.0.0.1", 8080)
        }
    }

    val signedIn get() = auth.currentUser?.uid == owner
    @Volatile private var messagingStarted = false

    suspend fun signIn(activity: Activity) {
        val option = GetGoogleIdOption.Builder()
            .setFilterByAuthorizedAccounts(false)
            .setServerClientId(activity.getString(R.string.study_web_client_id))
            .build()
        val request = GetCredentialRequest.Builder().addCredentialOption(option).build()
        val result = CredentialManager.create(activity).getCredential(activity, request)
        val token = GoogleIdTokenCredential.createFrom(result.credential.data).idToken
        auth.signInWithCredential(GoogleAuthProvider.getCredential(token, null)).await()
        if (!signedIn) {
            auth.signOut()
            throw IllegalArgumentException("Unexpected owner")
        }
    }

    suspend fun relay(): FirestoreRelay {
        if (BuildConfig.DEBUG) {
            // The local Auth emulator may have restarted since the last request.
            auth.signInWithCustomToken(emulatorToken()).await()
        }
        check(signedIn)
        if (!messagingStarted) refreshTopic()
        return FirestoreRelay(db, owner)
    }

    fun refreshTopic() {
        if (BuildConfig.DEBUG || !signedIn) return
        // A public topic carries a wake-up hint only. The worker always authenticates.
        messagingStarted = true
        FirebaseMessaging.getInstance().subscribeToTopic("sync")
            .addOnFailureListener { messagingStarted = false }
    }

    companion object {
        fun create(context: Context): FirebaseSession? {
            val options = FirebaseOptions.Builder()
            val uid: String
            if (BuildConfig.DEBUG) {
                uid = "study-owner"
                options.setApplicationId("1:1234567890:android:1234567890abcdef")
                    .setProjectId("demo-study")
                    .setApiKey("demo-study-local-only")
            } else {
                uid = context.getString(R.string.study_owner_uid)
                val project = context.getString(R.string.study_project_id)
                val app = context.getString(R.string.study_app_id)
                val key = context.getString(R.string.study_api_key)
                val sender = context.getString(R.string.study_sender_id)
                val client = context.getString(R.string.study_web_client_id)
                if (listOf(uid, project, app, key, sender, client).any { it.isBlank() }) return null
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
