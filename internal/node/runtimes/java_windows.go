package runtimes

import "runtime"

const noJava = "windows/" + runtime.GOARCH

// inJava is where the files of a build are in its archive.
var inJava place = belowFirst

// javaBuilds lists what this machine can run, best first.
func javaBuilds() []javaBuild { return []javaBuild{{"windows", adoptiumArch()}} }
