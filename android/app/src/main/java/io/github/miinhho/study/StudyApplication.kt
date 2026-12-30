package io.github.miinhho.study

import android.app.Application
import dagger.hilt.android.HiltAndroidApp
import io.github.miinhho.study.data.StudyRepository
import io.github.miinhho.study.sync.Sync
import javax.inject.Inject
import javax.inject.Provider

@HiltAndroidApp
class StudyApplication : Application() {
    @Inject lateinit var repository: Provider<StudyRepository>

    override fun onCreate() {
        super.onCreate()
        Sync.start(this)
        io.github.miinhho.study.analytics.Ux.initialize(this)
    }
}
