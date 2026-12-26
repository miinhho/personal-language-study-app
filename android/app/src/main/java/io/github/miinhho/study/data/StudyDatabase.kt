package io.github.miinhho.study.data

import android.content.Context
import androidx.room.Database
import androidx.room.Room
import androidx.room.RoomDatabase
import androidx.room.migration.Migration
import androidx.sqlite.db.SupportSQLiteDatabase
import dagger.Module
import dagger.Provides
import dagger.hilt.InstallIn
import dagger.hilt.android.qualifiers.ApplicationContext
import dagger.hilt.components.SingletonComponent
import javax.inject.Singleton

@Database(
    entities = [
        PracticeRow::class,
        ProgressRow::class,
        WordRow::class,
        SourceRow::class,
        MemoryRow::class,
        FolderRow::class,
        MembershipRow::class,
        EventRow::class,
        OutboxRow::class,
    ],
    version = 2,
    exportSchema = true,
)
abstract class StudyDatabase : RoomDatabase() {
    internal abstract fun study(): StudyDao

    companion object {
        // Version 1 recorded local history before transport was enabled.
        val enableSync = object : Migration(1, 2) {
            override fun migrate(db: SupportSQLiteDatabase) {
                db.execSQL(
                    """
                    CREATE TABLE outbox (
                        id TEXT NOT NULL PRIMARY KEY,
                        FOREIGN KEY(id) REFERENCES events(id) ON DELETE CASCADE
                    )
                    """.trimIndent(),
                )
                db.execSQL("INSERT INTO outbox(id) SELECT id FROM events")
            }
        }
    }
}

@Module
@InstallIn(SingletonComponent::class)
object DatabaseModule {
    @Provides
    @Singleton
    fun database(@ApplicationContext context: Context): StudyDatabase =
        Room.databaseBuilder(context, StudyDatabase::class.java, "study.db")
            .addMigrations(StudyDatabase.enableSync)
            .build()
}
