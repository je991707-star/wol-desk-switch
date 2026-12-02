# Keep kotlinx.serialization serializers
-keepattributes *Annotation*, InnerClasses
-dontnote kotlinx.serialization.AnnotationsKt
-keepclassmembers class kotlinx.serialization.json.** {
    *** Companion;
}
-keepclasseswithmembers class kotlinx.serialization.json.** {
    kotlinx.serialization.KSerializer serializer(...);
}
-keep,includedescriptorclasses class com.wol.app.data.**$$serializer { *; }
-keepclassmembers class com.wol.app.data.** {
    *** Companion;
}
-keepclasseswithmembers class com.wol.app.data.** {
    kotlinx.serialization.KSerializer serializer(...);
}
