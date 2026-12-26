package io.github.miinhho.study

import android.app.Application
import dagger.hilt.android.HiltAndroidApp
import javax.inject.Inject
import javax.inject.Provider

@HiltAndroidApp
class StudyApplication : Application() {
    @Inject lateinit var repository: Provider<StudyRepository>

    override fun onCreate() {
        super.onCreate()
        Sync.start(this)
    }
}
